package singbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/config"
)

// Status is the live view the panel shows for the sing-box sidecar.
type Status struct {
	Installed  bool   `json:"installed"`
	Configured bool   `json:"configured"`
	Running    bool   `json:"running"`
	Pid        int    `json:"pid"`
	Binary     string `json:"binary"`
	ConfigPath string `json:"configPath"`
	LogPath    string `json:"logPath"`
	ConfigHash string `json:"configHash"`
	StartedAt  int64  `json:"startedAt"`
	LastError  string `json:"lastError"`
}

// Manager supervises the single sing-box child process; the config file is
// rewritten on every Apply and the process only restarts when its hash moves.
type Manager struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	running    bool
	pid        int
	startedAt  int64
	lastErr    string
	configHash string
	statsAddr  string
	stats      *v2rayStats
	statsMu    sync.Mutex
}

var defaultManager = &Manager{}

// GetManager returns the process-wide sing-box manager.
func GetManager() *Manager { return defaultManager }

// SetStatsAddr points the traffic sampler at the core's v2ray_api listener.
func (m *Manager) SetStatsAddr(addr string) {
	m.statsMu.Lock()
	defer m.statsMu.Unlock()
	if m.statsAddr == addr {
		return
	}
	m.statsAddr = addr
	m.stats = nil
}

// CollectUserTraffic returns per-user byte deltas since the previous call.
func (m *Manager) CollectUserTraffic() map[string][2]int64 {
	m.statsMu.Lock()
	addr := m.statsAddr
	if m.stats == nil && addr != "" {
		m.stats = newV2rayStats(addr)
	}
	stats := m.stats
	m.statsMu.Unlock()
	if stats == nil {
		return nil
	}
	out, err := stats.CollectUsers()
	if err != nil {
		return nil
	}
	return out
}

// BinPath is where the release binary lives.
func BinPath() string {
	name := "sing-box"
	if filepath.Separator == '\\' {
		name = "sing-box.exe"
	}
	return filepath.Join(config.GetBinFolderPath(), name)
}

// ConfigPath is the generated config.json.
func ConfigPath() string {
	if override := os.Getenv("XSUI_SINGBOX_CONFIG_PATH"); override != "" {
		return override
	}
	return filepath.Join(config.GetDBFolderPath(), "singbox", "config.json")
}

// LogPath is the core's stdout/stderr sink.
func LogPath() string {
	return filepath.Join(config.GetLogFolder(), "singbox.log")
}

func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// WriteConfig persists the rendered config without touching the process, so
// the panel can pre-configure inbounds before the binary is installed.
func WriteConfig(data []byte) error {
	if err := os.MkdirAll(filepath.Dir(ConfigPath()), 0o755); err != nil {
		return err
	}
	return writeAtomic(ConfigPath(), data)
}

// Apply writes the config and restarts the process when the content changed
// or the process is not running.
func (m *Manager) Apply(data []byte) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hash := hashOf(data)
	if m.running && hash == m.configHash {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(ConfigPath()), 0o755); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(LogPath()), 0o755); err != nil {
		return false, err
	}
	if err := writeAtomic(ConfigPath(), data); err != nil {
		return false, err
	}
	if err := m.stopLocked(); err != nil {
		return false, err
	}
	if err := m.startLocked(); err != nil {
		return false, err
	}
	m.configHash = hash
	return true, nil
}

// EnsureRunning starts the core from the existing config when it is installed
// and enabled but not running.
func (m *Manager) EnsureRunning() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return nil
	}
	if _, err := os.Stat(BinPath()); err != nil {
		return fmt.Errorf("sing-box binary is not installed yet")
	}
	if _, err := os.Stat(ConfigPath()); err != nil {
		return fmt.Errorf("sing-box config is not generated yet")
	}
	return m.startLocked()
}

// Stop kills the supervised process and clears its running state.
func (m *Manager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopLocked()
}

func (m *Manager) startLocked() error {
	if _, err := os.Stat(BinPath()); err != nil {
		return fmt.Errorf("sing-box binary is not installed: %s", BinPath())
	}
	logFile, err := os.OpenFile(LogPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(context.Background(), BinPath(), "run", "-c", ConfigPath())
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = sysProcAttr()
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("start sing-box: %w", err)
	}
	m.cmd = cmd
	m.running = true
	m.pid = cmd.Process.Pid
	m.startedAt = time.Now().Unix()
	m.lastErr = ""
	go func() {
		waitErr := cmd.Wait()
		_ = logFile.Close()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.cmd == cmd {
			m.running = false
			m.pid = 0
			if waitErr != nil {
				m.lastErr = waitErr.Error()
			}
		}
	}()
	return nil
}

func (m *Manager) stopLocked() error {
	if !m.running || m.cmd == nil || m.cmd.Process == nil {
		m.running = false
		m.cmd = nil
		m.pid = 0
		return nil
	}
	_ = m.cmd.Process.Kill()
	deadline := time.Now().Add(5 * time.Second)
	for m.running && time.Now().Before(deadline) {
		m.mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		m.mu.Lock()
	}
	m.cmd = nil
	m.running = false
	m.pid = 0
	return nil
}

// Status reports the process facts without touching the core.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, binErr := os.Stat(BinPath())
	_, cfgErr := os.Stat(ConfigPath())
	return Status{
		Installed:  binErr == nil,
		Configured: cfgErr == nil,
		Running:    m.running,
		Pid:        m.pid,
		Binary:     BinPath(),
		ConfigPath: ConfigPath(),
		LogPath:    LogPath(),
		ConfigHash: m.configHash,
		StartedAt:  m.startedAt,
		LastError:  m.lastErr,
	}
}

// Logs returns the last lines of the core log.
func (m *Manager) Logs(lines int) ([]string, error) {
	if lines <= 0 {
		lines = 200
	}
	data, err := os.ReadFile(LogPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	all := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return all, nil
}

// Version asks the installed binary for its version string.
func Version() (string, error) {
	out, err := exec.CommandContext(context.Background(), BinPath(), "version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("sing-box version: %s", strings.TrimSpace(string(out)))
	}
	line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	_, value, ok := strings.Cut(line, " ")
	if !ok {
		return line, nil
	}
	return strings.TrimSpace(value), nil
}

// ReadVersionFile returns the version recorded next to the binary, if any.
func ReadVersionFile() string {
	data, err := os.ReadFile(BinPath() + ".version")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// WriteVersionFile records the installed release so the page can show it.
func WriteVersionFile(version string) error {
	return os.WriteFile(BinPath()+".version", []byte(strings.TrimSpace(version)), 0o644)
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
