package nginx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Env is the nginx layout this host uses; Apply only writes inside it.
type Env struct {
	Binary      string `json:"binary"`
	ConfPath    string `json:"confPath"`
	ConfDir     string `json:"confDir"`
	IncludePath string `json:"includePath"`
}

// HTTPConfPath is the managed file inside the http context.
func (e Env) HTTPConfPath() string { return filepath.Join(e.ConfDir, "xs-ui-front-http.conf") }

// Status is what the panel shows on the Nginx page.
type Status struct {
	Installed  bool   `json:"installed"`
	Running    bool   `json:"running"`
	Version    string `json:"version"`
	ConfPath   string `json:"confPath"`
	TestOutput string `json:"testOutput"`
	TestOK     bool   `json:"testOk"`
	IncludeOK  bool   `json:"includeOk"`
}

// Detect locates nginx and its configuration layout.
func Detect() (Env, error) {
	binary, err := exec.LookPath("nginx")
	if err != nil {
		for _, candidate := range []string{"/usr/sbin/nginx", "/usr/local/sbin/nginx", "/usr/local/nginx/sbin/nginx"} {
			if _, statErr := os.Stat(candidate); statErr == nil {
				binary = candidate
				break
			}
		}
	}
	if binary == "" {
		return Env{}, errors.New("nginx is not installed")
	}
	confPath := "/etc/nginx/nginx.conf"
	if _, err := os.Stat(confPath); err != nil {
		// The compiled-in prefix wins when the distro keeps nginx elsewhere.
		if out, cmdErr := exec.Command(binary, "-V").CombinedOutput(); cmdErr == nil {
			if found := extractConfPath(string(out)); found != "" {
				confPath = found
			}
		}
	}
	return Env{
		Binary:      binary,
		ConfPath:    confPath,
		ConfDir:     filepath.Join(filepath.Dir(confPath), "conf.d"),
		IncludePath: filepath.Join(filepath.Dir(confPath), "xs-ui-stream.conf"),
	}, nil
}

func extractConfPath(output string) string {
	const marker = "--conf-path="
	idx := strings.Index(output, marker)
	if idx < 0 {
		return ""
	}
	rest := output[idx+len(marker):]
	if end := strings.IndexAny(rest, " \t\n"); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// Manager runs the nginx commands around the generated files.
type Manager struct{}

// Apply writes both managed files, wires the stream include, validates with
// nginx -t and rolls the previous files back when validation fails.
func (m *Manager) Apply(ctx context.Context, env Env, d FrontData) (Applied, error) {
	if err := Validate(d.Front); err != nil {
		return Applied{}, err
	}
	httpConf, err := RenderHTTP(d)
	if err != nil {
		return Applied{}, err
	}
	streamConf, err := RenderStream(d)
	if err != nil {
		return Applied{}, err
	}
	backup, err := newBackup(env)
	if err != nil {
		return Applied{}, err
	}
	if err := backup.capture(env, true); err != nil {
		return Applied{}, err
	}
	if err := writeFileAtomic(env.HTTPConfPath(), []byte(httpConf)); err != nil {
		return Applied{}, err
	}
	if err := writeFileAtomic(env.IncludePath, []byte(streamConf)); err != nil {
		return Applied{}, err
	}
	conf, err := os.ReadFile(env.ConfPath)
	if err != nil {
		return Applied{}, err
	}
	patched, changed := EnsureStreamInclude(string(conf), env.IncludePath)
	if changed {
		if err := writeFileAtomic(env.ConfPath, []byte(patched)); err != nil {
			return Applied{}, err
		}
	}
	if out, err := m.Test(ctx, env); err != nil {
		_ = backup.restore()
		return Applied{}, fmt.Errorf("nginx -t rejected the generated config: %s", strings.TrimSpace(out))
	}
	if err := m.Reload(ctx, env); err != nil {
		return Applied{}, err
	}
	return Applied{
		HTTPConf:   env.HTTPConfPath(),
		StreamConf: env.IncludePath,
		BackupDir:  backup.dir,
	}, nil
}

// Remove drops the managed files and the include line, then reloads nginx.
func (m *Manager) Remove(ctx context.Context, env Env) error {
	backup, err := newBackup(env)
	if err != nil {
		return err
	}
	if err := backup.capture(env, false); err != nil {
		return err
	}
	conf, err := os.ReadFile(env.ConfPath)
	if err == nil {
		updated, changed := removeStreamInclude(string(conf), env.IncludePath)
		if changed {
			if err := writeFileAtomic(env.ConfPath, []byte(updated)); err != nil {
				return err
			}
		}
	}
	_ = os.Remove(env.HTTPConfPath())
	_ = os.Remove(env.IncludePath)
	if _, err := m.Test(ctx, env); err != nil {
		_ = backup.restore()
		return err
	}
	return m.Reload(ctx, env)
}

func removeStreamInclude(conf, includePath string) (string, bool) {
	line := "include " + includePath + ";"
	lines := strings.Split(conf, "\n")
	removed := false
	out := make([]string, 0, len(lines))
	for _, lineText := range lines {
		if strings.Contains(lineText, line) {
			removed = true
			continue
		}
		out = append(out, lineText)
	}
	if !removed {
		return conf, false
	}
	return strings.Join(out, "\n"), true
}

// Test runs nginx -t and returns its combined output.
func (m *Manager) Test(ctx context.Context, env Env) (string, error) {
	out, err := exec.CommandContext(ctx, env.Binary, "-t").CombinedOutput()
	return string(out), err
}

// Reload asks systemd first because the distro unit may keep extra state.
func (m *Manager) Reload(ctx context.Context, env Env) error {
	if out, err := exec.CommandContext(ctx, "systemctl", "reload", "nginx").CombinedOutput(); err == nil {
		return nil
	} else if !strings.Contains(string(out), "not found") {
		return fmt.Errorf("systemctl reload nginx: %s", strings.TrimSpace(string(out)))
	}
	out, err := exec.CommandContext(ctx, env.Binary, "-s", "reload").CombinedOutput()
	if err != nil {
		return fmt.Errorf("nginx -s reload: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// Inspect reports the layout, version and a live nginx -t result.
func (m *Manager) Inspect(ctx context.Context, env Env) Status {
	status := Status{Installed: true, ConfPath: env.ConfPath}
	if out, err := exec.CommandContext(ctx, env.Binary, "-v").CombinedOutput(); err == nil {
		status.Version = strings.TrimSpace(string(out))
	}
	if out, err := m.Test(ctx, env); err != nil {
		status.TestOutput = strings.TrimSpace(out)
	} else {
		status.TestOK = true
	}
	conf, err := os.ReadFile(env.ConfPath)
	status.IncludeOK = err == nil && strings.Contains(string(conf), env.IncludePath)
	if out, err := exec.CommandContext(ctx, "systemctl", "is-active", "nginx").CombinedOutput(); err == nil {
		status.Running = strings.TrimSpace(string(out)) == "active"
	}
	return status
}

// Applied names the files an Apply wrote.
type Applied struct {
	HTTPConf   string `json:"httpConf"`
	StreamConf string `json:"streamConf"`
	BackupDir  string `json:"backupDir"`
}

type backupSet struct {
	dir   string
	files map[string][]byte
}

func newBackup(env Env) (*backupSet, error) {
	dir := filepath.Join(filepath.Dir(env.ConfPath), "xs-ui-backups", time.Now().Format("20060102-150405.000"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &backupSet{dir: dir, files: map[string][]byte{}}, nil
}

func (b *backupSet) capture(env Env, includeConf bool) error {
	targets := []string{env.HTTPConfPath(), env.IncludePath}
	if includeConf {
		targets = append(targets, env.ConfPath)
	}
	for _, target := range targets {
		data, err := os.ReadFile(target)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		b.files[target] = data
		if err := os.WriteFile(filepath.Join(b.dir, strings.ReplaceAll(strings.TrimPrefix(target, string(filepath.Separator)), string(filepath.Separator), "_")), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (b *backupSet) restore() error {
	for target, data := range b.files {
		if err := writeFileAtomic(target, data); err != nil {
			return err
		}
	}
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
