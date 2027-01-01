package service

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/config"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/nginx"
	"github.com/yangxiaobai118/xs-ui/v3/internal/singbox"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

// OpsService aggregates the operational views (cores, ports, certificates,
// logs, doctor, snapshots, audit, alerts and SNI topology) for the ops page.
type OpsService struct {
	settingService SettingService
	serverService  ServerService
}

type OpsCore struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Version string `json:"version"`
	Detail  string `json:"detail"`
}

type OpsPort struct {
	Owner    string `json:"owner"`
	Label    string `json:"label"`
	Listen   string `json:"listen"`
	Port     int    `json:"port"`
	Conflict bool   `json:"conflict"`
}

type OpsCert struct {
	Owner    string `json:"owner"`
	Path     string `json:"path"`
	Subject  string `json:"subject"`
	Issuer   string `json:"issuer"`
	NotAfter string `json:"notAfter"`
	Days     int    `json:"days"`
	Error    string `json:"error"`
}

type OpsRetention struct {
	AuditDays    int `json:"auditDays"`
	SnapshotKeep int `json:"snapshotKeep"`
}

// Retention reports how long audit rows live and how many snapshots to keep.
func (s *OpsService) Retention() OpsRetention {
	days, err := s.settingService.getInt("auditRetentionDays")
	if err != nil {
		days = 90
	}
	keep, err := s.settingService.getInt("snapshotRetentionCount")
	if err != nil {
		keep = 20
	}
	return OpsRetention{AuditDays: days, SnapshotKeep: keep}
}

// SetRetention stores the retention policy; 0 keeps rows or snapshots forever.
func (s *OpsService) SetRetention(auditDays, snapshotKeep int) error {
	if auditDays < 0 || auditDays > 3650 {
		return fmt.Errorf("audit retention days must be between 0 and 3650")
	}
	if snapshotKeep < 0 || snapshotKeep > 1000 {
		return fmt.Errorf("snapshot retention count must be between 0 and 1000")
	}
	if err := s.settingService.setInt("auditRetentionDays", auditDays); err != nil {
		return err
	}
	return s.settingService.setInt("snapshotRetentionCount", snapshotKeep)
}

// CleanupRetention trims audit rows, snapshot files and expired revoked sessions past their lifetime.
func (s *OpsService) CleanupRetention() error {
	if err := database.GetDB().Where("expires_at < ?", time.Now().UnixMilli()).Delete(&model.RevokedSession{}).Error; err != nil {
		return err
	}
	policy := s.Retention()
	if policy.AuditDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -policy.AuditDays).UnixMilli()
		if err := database.GetDB().Where("at < ?", cutoff).Delete(&model.AuditLog{}).Error; err != nil {
			return err
		}
	}
	if policy.SnapshotKeep > 0 {
		snapshots, err := s.Snapshots()
		if err != nil {
			return err
		}
		keep := policy.SnapshotKeep
		if keep > len(snapshots) {
			keep = len(snapshots)
		}
		for _, snapshot := range snapshots[keep:] {
			if err := os.Remove(filepath.Join(snapshotDir(), snapshot.Name)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

type OpsCheck struct {
	Level  string `json:"level"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type OpsSnapshot struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"createdAt"`
}

type OpsTopology struct {
	Domain  string `json:"domain"`
	Backend string `json:"backend"`
	Kind    string `json:"kind"`
	Enabled bool   `json:"enabled"`
}

type opsSnapshotData struct {
	Version    string `json:"version"`
	CreatedAt  int64  `json:"createdAt"`
	XrayConfig string `json:"xrayConfig"`
	Singbox    string `json:"singboxConfig"`
	NginxHTTP  string `json:"nginxHttp"`
	NginxSNI   string `json:"nginxSni"`
}

func (s *OpsService) logAction(action, detail string) {
	_ = database.GetDB().Create(&model.AuditLog{At: time.Now().UnixMilli(), Actor: "panel", Action: action, Detail: detail}).Error
}

func (s *OpsService) Cores() []OpsCore {
	xrayRunning := processRunning("xray")
	sb := singbox.GetManager().Status()
	nginxRunning := processRunning("nginx")
	cores := []OpsCore{
		{Name: "panel", State: "running", Version: config.GetPanelVersion(), Detail: "serving this request"},
		{Name: "xray", State: "stopped", Version: xrayCoreVersion(), Detail: managedBinaryDetail(xray.GetBinaryPath(), xrayRunning)},
		{Name: "sing-box", State: "stopped", Version: singbox.ReadVersionFile(), Detail: managedBinaryDetail(singbox.BinPath(), sb.Running)},
		{Name: "nginx", State: "stopped", Version: nginxCoreVersion(), Detail: nginxBinaryDetail(nginxRunning)},
	}
	if xrayRunning {
		cores[1].State = "running"
	}
	if sb.Running {
		cores[2].State = "running"
	}
	if nginxRunning {
		cores[3].State = "running"
	}
	return cores
}

// managedBinaryDetail reports presence of a core at its managed install path;
// PATH lookup lied for xray and sing-box, which live in the xs-ui bin folder.
func managedBinaryDetail(path string, running bool) string {
	if _, err := os.Stat(path); err != nil {
		return "not installed"
	}
	if running {
		return "running"
	}
	return "installed, stopped"
}

func nginxBinaryDetail(running bool) string {
	if _, err := nginx.Detect(); err != nil {
		return "not installed"
	}
	if running {
		return "running"
	}
	return "installed, stopped"
}

// xrayCoreVersion reports the managed xray binary version.
func xrayCoreVersion() string {
	binDir := config.GetBinFolderPath()
	entries, err := os.ReadDir(binDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "xray") {
			continue
		}
		out, err := exec.CommandContext(context.Background(), filepath.Join(binDir, entry.Name()), "-version").CombinedOutput()
		if err != nil {
			continue
		}
		fields := strings.Fields(string(out))
		if len(fields) >= 2 {
			return fields[1]
		}
	}
	return ""
}

// nginxCoreVersion reports the installed nginx version.
func nginxCoreVersion() string {
	env, err := nginx.Detect()
	if err != nil {
		return ""
	}
	out, err := exec.CommandContext(context.Background(), env.Binary, "-v").CombinedOutput()
	if err != nil {
		return ""
	}
	text := string(out)
	idx := strings.Index(text, "nginx/")
	if idx < 0 {
		return ""
	}
	fields := strings.Fields(text[idx+len("nginx/"):])
	if len(fields) == 0 {
		return ""
	}
	return strings.Trim(fields[0], ",;")
}

func (s *OpsService) RestartCore(name string) error {
	switch name {
	case "xray":
		return s.serverService.RestartXrayService()
	case "sing-box":
		manager := singbox.GetManager()
		_ = manager.Stop()
		return manager.EnsureRunning()
	case "nginx":
		if err := exec.CommandContext(context.Background(), "systemctl", "is-active", "--quiet", "nginx").Run(); err != nil {
			output, startErr := exec.CommandContext(context.Background(), "systemctl", "start", "nginx").CombinedOutput()
			if startErr != nil {
				return fmt.Errorf("start nginx: %s", strings.TrimSpace(string(output)))
			}
			return nil
		}
		env, err := nginx.Detect()
		if err != nil {
			return err
		}
		return (&nginx.Manager{}).Reload(context.Background(), env)
	default:
		return fmt.Errorf("core %q cannot be restarted from the panel", name)
	}
}

func (s *OpsService) StopCore(name string) error {
	switch name {
	case "xray":
		return s.serverService.StopXrayService()
	case "sing-box":
		return singbox.GetManager().Stop()
	case "nginx":
		output, err := exec.CommandContext(context.Background(), "systemctl", "stop", "nginx").CombinedOutput()
		if err != nil {
			return fmt.Errorf("stop nginx: %s", strings.TrimSpace(string(output)))
		}
		return nil
	default:
		return fmt.Errorf("core %q cannot be stopped from the panel", name)
	}
}

// needsLECAFallback spots ZeroSSL's missing EAB credentials, which break the
// default CA; Let's Encrypt needs no EAB and always signs the same request.
func needsLECAFallback(output string) bool {
	return strings.Contains(output, "EAB") || strings.Contains(output, "_eab_kid")
}

// CertIssueRequest describes one acme.sh issuance.
type CertIssueRequest struct {
	Domain    string `json:"domain" form:"domain"`
	Email     string `json:"email" form:"email"`
	Webroot   string `json:"webroot" form:"webroot"`
	Staging   bool   `json:"staging" form:"staging"`
	Mode      string `json:"mode" form:"mode"`
	CfToken   string `json:"cfToken" form:"cfToken"`
	CfAccount string `json:"cfAccount" form:"cfAccount"`
}

// CertIssueResult carries the acme.sh output and the installed file paths.
type CertIssueResult struct {
	Output   string `json:"output"`
	CertFile string `json:"certFile"`
	KeyFile  string `json:"keyFile"`
}

// CertIssueStatus reports the background issuance state.
type CertIssueStatus struct {
	Running   bool   `json:"running"`
	Output    string `json:"output"`
	Error     string `json:"error"`
	StartedAt int64  `json:"startedAt"`
}

var certIssueState = struct {
	mu      sync.Mutex
	running bool
	result  CertIssueResult
	err     error
	started time.Time
}{}

// StartCertificateIssue runs issuance in the background so that stopping
// nginx cannot abort the HTTP response that started it.
func (s *OpsService) StartCertificateIssue(req CertIssueRequest) error {
	certIssueState.mu.Lock()
	if certIssueState.running {
		certIssueState.mu.Unlock()
		return fmt.Errorf("certificate issuance is already running")
	}
	certIssueState.running = true
	certIssueState.result = CertIssueResult{}
	certIssueState.err = nil
	certIssueState.started = time.Now()
	certIssueState.mu.Unlock()
	go func() {
		time.Sleep(2 * time.Second)
		result, err := s.IssueCertificate(context.Background(), req)
		certIssueState.mu.Lock()
		certIssueState.result = result
		certIssueState.err = err
		certIssueState.running = false
		certIssueState.mu.Unlock()
	}()
	return nil
}

// CertificateIssueStatus returns the current background issuance state.
func (s *OpsService) CertificateIssueStatus() CertIssueStatus {
	certIssueState.mu.Lock()
	defer certIssueState.mu.Unlock()
	status := CertIssueStatus{
		Running:   certIssueState.running,
		Output:    certIssueState.result.Output,
		StartedAt: certIssueState.started.Unix(),
	}
	if certIssueState.err != nil {
		status.Error = certIssueState.err.Error()
	}
	return status
}

// ensureACME returns acme.sh, installing it from the official script when missing.
func acmeHome() string {
	// ProtectHome=read-only blocks /root; keep acme.sh state beside the DB.
	if dir := filepath.Dir(config.GetDBPath()); dir != "" && dir != "." {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	return "/etc/xs-ui"
}

func nginxActive() bool {
	return exec.CommandContext(context.Background(), "systemctl", "is-active", "--quiet", "nginx").Run() == nil
}

func nginxStop() {
	_ = exec.CommandContext(context.Background(), "systemctl", "stop", "nginx").Run()
}

func nginxStart() {
	_ = exec.CommandContext(context.Background(), "systemctl", "start", "nginx").Run()
}

func ensureACME(ctx context.Context, email string) (string, string, error) {
	if path, err := exec.LookPath("acme.sh"); err == nil {
		return path, "", nil
	}
	home := acmeHome()
	candidates := []string{
		filepath.Join(home, ".acme.sh", "acme.sh"),
		"/root/.acme.sh/acme.sh",
		"/.acme.sh/acme.sh",
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, "", nil
		}
	}
	if _, err := exec.LookPath("curl"); err != nil {
		return "", "", fmt.Errorf("acme.sh is not installed and curl is unavailable")
	}
	installCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	script := `curl -fsSL https://get.acme.sh | sh -s email="$1"`
	cmd := exec.CommandContext(installCtx, "sh", "-c", script, "sh", email)
	cmd.Env = append(os.Environ(), "HOME="+home)
	output, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err != nil {
		return "", text, fmt.Errorf("install acme.sh: %s", text)
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, text, nil
		}
	}
	if path, err := exec.LookPath("acme.sh"); err == nil {
		return path, text, nil
	}
	return "", text, fmt.Errorf("acme.sh installed but not found at %s", candidates[0])
}

// IssueCertificate runs acme.sh and installs the certificate into the panel paths.
func (s *OpsService) IssueCertificate(ctx context.Context, req CertIssueRequest) (CertIssueResult, error) {
	result := CertIssueResult{}
	rawDomain := strings.TrimSpace(req.Domain)
	domains := make([]string, 0, 3)
	for _, part := range strings.FieldsFunc(rawDomain, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	}) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.ContainsAny(part, "/;{}|\"'`$()") {
			return result, fmt.Errorf("invalid domain")
		}
		domains = append(domains, part)
	}
	if len(domains) == 0 {
		return result, fmt.Errorf("invalid domain")
	}
	domain := domains[0]
	webroot := strings.TrimSpace(req.Webroot)
	if strings.ContainsAny(webroot, "\n\r;|&`$()") {
		return result, fmt.Errorf("invalid webroot")
	}
	email := strings.TrimSpace(req.Email)
	if strings.ContainsAny(email, " \n\r;|&`$()") {
		return result, fmt.Errorf("invalid email")
	}
	acme, installOutput, err := ensureACME(ctx, email)
	if err != nil {
		return result, err
	}
	result.Output = installOutput
	dnsMode := strings.EqualFold(strings.TrimSpace(req.Mode), "dns")
	if dnsMode {
		if strings.TrimSpace(req.CfToken) == "" {
			return result, fmt.Errorf("Cloudflare API token is required for DNS validation")
		}
		_ = (&SettingService{}).SetCertDNSConfig("dns", req.CfToken, req.CfAccount)
	}
	if webroot == "" && !dnsMode {
		wasActive := nginxActive()
		if wasActive {
			nginxStop()
		}
		defer func() {
			if wasActive {
				nginxStart()
			}
		}()
	}
	var args []string
	if dnsMode {
		args = []string{"--issue", "--force", "--dns", "dns_cf"}
	} else {
		args = []string{"--issue", "--force"}
	}
	for _, item := range domains {
		args = append(args, "-d", item)
	}
	if webroot != "" {
		args = append(args, "--webroot", webroot)
	} else if !dnsMode {
		args = append(args, "--standalone")
	}
	if email != "" {
		args = append(args, "--accountemail", email)
	}
	if req.Staging {
		args = append(args, "--staging")
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	runACME := func(acmeArgs []string) ([]byte, error) {
		cmd := exec.CommandContext(runCtx, acme, acmeArgs...)
		cmd.Env = append(os.Environ(), "HOME="+acmeHome())
		if dnsMode {
			cmd.Env = append(cmd.Env, "CF_Token="+req.CfToken, "CF_Account_ID="+req.CfAccount)
		}
		return cmd.CombinedOutput()
	}
	output, err := runACME(args)
	if err != nil && needsLECAFallback(string(output)) {
		retry := append(append([]string{}, args...), "--server", "letsencrypt")
		if retryOutput, retryErr := runACME(retry); retryErr == nil {
			output, err = retryOutput, nil
		} else {
			output = append(output, retryOutput...)
		}
	}
	result.Output = strings.TrimSpace(string(output))
	if err != nil {
		return result, fmt.Errorf("acme.sh failed: %s", result.Output)
	}
	cert, _ := s.settingService.GetCertFile()
	key, _ := s.settingService.GetKeyFile()
	if cert == "" || key == "" {
		dir := filepath.Join(filepath.Dir(config.GetDBPath()), "cert")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return result, err
		}
		cert = filepath.Join(dir, "fullchain.pem")
		key = filepath.Join(dir, "key.pem")
		if err := s.settingService.SetCertFile(cert); err != nil {
			return result, err
		}
		if err := s.settingService.SetKeyFile(key); err != nil {
			return result, err
		}
	}
	if cert != "" && key != "" {
		install := exec.CommandContext(runCtx, acme, "--install-cert", "-d", domain,
			"--key-file", key, "--fullchain-file", cert,
			"--reloadcmd", "systemctl reload nginx || true")
		install.Env = append(os.Environ(), "HOME="+acmeHome())
		installOutput, installErr := install.CombinedOutput()
		result.Output += "\n" + strings.TrimSpace(string(installOutput))
		if installErr != nil {
			return result, fmt.Errorf("install certificate: %s", strings.TrimSpace(string(installOutput)))
		}
		result.CertFile = cert
		result.KeyFile = key
	}
	s.logAction("cert.issue", domain)
	return result, nil
}

func (s *OpsService) Ports() []OpsPort {
	db := database.GetDB()
	var inbounds []model.Inbound
	db.Find(&inbounds)
	var sbInbounds []model.SingboxInbound
	db.Find(&sbInbounds)
	var front model.NginxFront
	db.First(&front)

	ports := []OpsPort{{Owner: "panel", Label: "panel", Listen: s.listen(), Port: s.panelPort()}}
	ports = append(ports, OpsPort{Owner: "panel", Label: "subscription", Listen: s.listen(), Port: s.subPort()})
	ports = append(ports, OpsPort{Owner: "nginx", Label: "https", Listen: "0.0.0.0", Port: front.HTTPSPort})
	ports = append(ports, OpsPort{Owner: "nginx", Label: "http", Listen: "0.0.0.0", Port: front.HTTPPort})
	if front.InternalTLSPort > 0 {
		ports = append(ports, OpsPort{Owner: "nginx", Label: "internal tls", Listen: "127.0.0.1", Port: front.InternalTLSPort})
	}
	if addr := singboxStatsAddress(); addr != "" {
		if idx := strings.LastIndex(addr, ":"); idx > 0 {
			if statsPort, err := strconv.Atoi(addr[idx+1:]); err == nil {
				ports = append(ports, OpsPort{Owner: "sing-box", Label: "clash api", Listen: addr[:idx], Port: statsPort})
			}
		}
	}
	for _, inbound := range inbounds {
		if inbound.Enable {
			ports = append(ports, OpsPort{Owner: "xray", Label: inbound.Remark, Listen: inbound.Listen, Port: inbound.Port})
		}
	}
	for _, inbound := range sbInbounds {
		if inbound.Enable {
			ports = append(ports, OpsPort{Owner: "sing-box", Label: inbound.Tag, Listen: inbound.Listen, Port: inbound.Port})
		}
	}
	for i := range ports {
		for j := range ports {
			if i != j && ports[i].Port == ports[j].Port && ports[i].Port > 0 && opsListenOverlaps(ports[i].Listen, ports[j].Listen) {
				ports[i].Conflict = true
			}
		}
	}
	ownerRank := map[string]int{"nginx": 0, "xray": 1, "sing-box": 2, "panel": 3}
	sort.SliceStable(ports, func(i, j int) bool {
		ri, rj := ownerRank[ports[i].Owner], ownerRank[ports[j].Owner]
		if ri != rj {
			return ri < rj
		}
		return ports[i].Port < ports[j].Port
	})
	return ports
}

func (s *OpsService) Certificates() []OpsCert {
	paths := map[string]string{}
	if cert, err := s.settingService.GetCertFile(); err == nil && cert != "" {
		paths["panel"] = cert
	} else {
		home := acmeHome()
		for _, base := range []string{filepath.Join(home, ".acme.sh"), "/.acme.sh"} {
			matches, _ := filepath.Glob(filepath.Join(base, "*_ecc", "fullchain.cer"))
			if len(matches) == 0 {
				matches, _ = filepath.Glob(filepath.Join(base, "*", "fullchain.cer"))
			}
			if len(matches) > 0 {
				paths["panel (acme)"] = matches[0]
				break
			}
		}
	}
	var front model.NginxFront
	if err := database.GetDB().First(&front).Error; err == nil && front.CertFile != "" {
		paths["nginx"] = front.CertFile
	}
	var sbInbounds []model.SingboxInbound
	database.GetDB().Find(&sbInbounds)
	for _, inbound := range sbInbounds {
		if inbound.CertFile != "" {
			paths["sing-box "+inbound.Tag] = inbound.CertFile
		}
	}
	var inbounds []model.Inbound
	database.GetDB().Find(&inbounds)
	for _, inbound := range inbounds {
		paths["xray "+inbound.Remark] = firstCertFile(inbound.StreamSettings)
	}
	var certs []OpsCert
	for owner, path := range paths {
		if path == "" {
			continue
		}
		certs = append(certs, readCertificate(owner, path))
	}
	sort.Slice(certs, func(i, j int) bool { return certs[i].Owner < certs[j].Owner })
	return certs
}

// CertRenewScheduleView is the configurable daily renewal time.
type CertRenewScheduleView struct {
	Enabled   bool   `json:"enabled"`
	Time      string `json:"time"`
	LastOK    bool   `json:"lastOk"`
	LastAt    string `json:"lastAt"`
	LastError string `json:"lastError"`
}

func (s *OpsService) CertRenewSchedule() CertRenewScheduleView {
	enable, at := (&SettingService{}).CertRenewSchedule()
	return CertRenewScheduleView{Enabled: enable, Time: at}
}

func (s *OpsService) SetCertRenewSchedule(enable bool, at string) error {
	if at == "" {
		return fmt.Errorf("renewal time is required")
	}
	if _, err := time.Parse("15:04", at); err != nil {
		return fmt.Errorf("renewal time must be HH:MM")
	}
	return (&SettingService{}).SetCertRenewSchedule(enable, at)
}

func (s *OpsService) CertConfig() CertConfig {
	return (&SettingService{}).CertConfig()
}

func (s *OpsService) SetCertConfig(config CertConfig) error {
	return (&SettingService{}).SetCertConfig(config)
}

// RestartCoresForCertificate reloads nginx and restarts sing-box and Xray so
// every core presents the renewed certificate.
func (s *OpsService) RestartCoresForCertificate() {
	_ = exec.CommandContext(context.Background(), "systemctl", "reload", "nginx").Run()
	manager := singbox.GetManager()
	_ = manager.Stop()
	_ = manager.EnsureRunning()
	_ = s.serverService.RestartXrayService()
}

// RenewExpiringCertificates renews panel-managed certificates inside 30 days.
func (s *OpsService) RenewExpiringCertificates(ctx context.Context) (bool, error) {
	certIssueState.mu.Lock()
	running := certIssueState.running
	certIssueState.mu.Unlock()
	if running {
		return false, nil
	}
	base := filepath.Join(acmeHome(), ".acme.sh")
	entries, err := os.ReadDir(base)
	if err != nil {
		return false, nil
	}
	renewed := false
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		domain := strings.TrimSuffix(entry.Name(), "_ecc")
		raw, readErr := os.ReadFile(filepath.Join(base, entry.Name(), "fullchain.cer"))
		if readErr != nil {
			continue
		}
		block, _ := pem.Decode(raw)
		if block == nil {
			continue
		}
		cert, parseErr := x509.ParseCertificate(block.Bytes)
		if parseErr != nil {
			continue
		}
		if time.Until(cert.NotAfter) > 30*24*time.Hour {
			continue
		}
		mode, token, account := (&SettingService{}).CertDNSConfig()
		if _, issueErr := s.IssueCertificate(ctx, CertIssueRequest{Domain: domain, Mode: mode, CfToken: token, CfAccount: account}); issueErr != nil {
			_ = (&SettingService{}).SetCertRenewResult(CertRenewResult{At: time.Now().Format("2006-01-02 15:04"), Error: issueErr.Error()})
			return true, issueErr
		}
		renewed = true
	}
	if renewed {
		_ = (&SettingService{}).SetCertRenewResult(CertRenewResult{OK: true, At: time.Now().Format("2006-01-02 15:04")})
	}
	return renewed, nil
}

func (s *OpsService) Logs(service string, lines int) ([]string, error) {
	if lines <= 0 || lines > 2000 {
		lines = 200
	}
	switch service {
	case "sing-box":
		return singbox.GetManager().Logs(lines)
	case "xray":
		entries := s.serverService.GetLogs(strconv.Itoa(lines), "", "")
		if len(entries) == 0 {
			if out, err := exec.CommandContext(context.Background(), "journalctl", "-u", "xs-ui", "-n", strconv.Itoa(lines*4), "--no-pager").Output(); err == nil {
				for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
					if strings.Contains(strings.ToLower(line), "xray") {
						entries = append(entries, line)
					}
				}
				if len(entries) > lines {
					entries = entries[len(entries)-lines:]
				}
			}
		}
		return entries, nil
	case "nginx":
		return tailFile("/var/log/nginx/error.log", lines), nil
	case "panel", "sub", "":
		entries := tailFile(filepath.Join(config.GetLogFolder(), "xs-ui.log"), lines)
		if len(entries) == 0 {
			if out, err := exec.CommandContext(context.Background(), "journalctl", "-u", "xs-ui", "-n", strconv.Itoa(lines), "--no-pager").Output(); err == nil {
				entries = strings.Split(strings.TrimRight(string(out), "\n"), "\n")
			}
		}
		return entries, nil
	default:
		return nil, fmt.Errorf("unknown service %q", service)
	}
}

var cloudflaredOriginPattern = regexp.MustCompile(`service:\s*(https?)://(?:127\.0\.0\.1|localhost|\[::1\]):(\d+)`)

// cloudflaredOriginScheme reports the configured origin scheme for port.
func cloudflaredOriginScheme(port int) (string, bool) {
	home, _ := os.UserHomeDir()
	candidates := []string{"/etc/cloudflared/config.yml", "/etc/cloudflared/config.yaml"}
	if home != "" {
		candidates = append(candidates, filepath.Join(home, ".cloudflared", "config.yml"), filepath.Join(home, ".cloudflared", "config.yaml"))
	}
	wantPort := strconv.Itoa(port)
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, match := range cloudflaredOriginPattern.FindAllStringSubmatch(string(data), -1) {
			if match[2] == wantPort {
				return match[1], true
			}
		}
	}
	return "", false
}

func (s *OpsService) Doctor() []OpsCheck {
	var checks []OpsCheck
	checks = append(checks, coreCheck("xray", "xray", processRunning("xray")))
	checks = append(checks, coreCheck("sing-box", "sing-box", singbox.GetManager().Status().Running))
	checks = append(checks, coreCheck("nginx", "nginx", processRunning("nginx")))
	if env, err := nginx.Detect(); err == nil {
		if output, err := (&nginx.Manager{}).Test(context.Background(), env); err != nil {
			checks = append(checks, OpsCheck{Level: "error", Title: "Nginx config", Detail: strings.TrimSpace(output)})
		} else {
			checks = append(checks, OpsCheck{Level: "ok", Title: "Nginx config", Detail: "Config test passed"})
		}
	}
	if cert, err := s.settingService.GetCertFile(); err == nil && strings.TrimSpace(cert) != "" {
		if port, err := s.settingService.GetListenPort(); err == nil {
			if scheme, ok := cloudflaredOriginScheme(port); ok && scheme == "http" {
				checks = append(checks, OpsCheck{
					Level:  "warn",
					Title:  "Cloudflare Tunnel origin",
					Detail: fmt.Sprintf("The panel serves HTTPS but the tunnel origin for port %d is http://; requests will redirect-loop. Clear the panel certificate or switch the origin to https:// with noTLSVerify.", port),
				})
			}
		}
	}
	for _, cert := range s.Certificates() {
		if cert.Error != "" {
			checks = append(checks, OpsCheck{Level: "warn", Title: "Certificate " + cert.Owner, Detail: cert.Error})
		} else if cert.Days <= 30 {
			checks = append(checks, OpsCheck{Level: "warn", Title: "Certificate " + cert.Owner, Detail: fmt.Sprintf("Expires in %d days", cert.Days)})
		}
	}
	ports := s.Ports()
	for _, port := range ports {
		if port.Conflict {
			checks = append(checks, OpsCheck{Level: "error", Title: "Port conflict", Detail: fmt.Sprintf("%s:%d (%s) is also used by another listener", port.Listen, port.Port, port.Owner)})
		}
	}
	if _, err := os.Stat(config.GetDBPath()); err != nil {
		checks = append(checks, OpsCheck{Level: "warn", Title: "Database", Detail: err.Error()})
	}
	if len(checks) == 0 {
		checks = append(checks, OpsCheck{Level: "ok", Title: "All checks passed", Detail: ""})
	}
	return checks
}

func (s *OpsService) Snapshots() ([]OpsSnapshot, error) {
	dir := snapshotDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []OpsSnapshot{}, nil
		}
		return nil, err
	}
	var snapshots []OpsSnapshot
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		snapshots = append(snapshots, OpsSnapshot{Name: entry.Name(), Size: info.Size(), CreatedAt: info.ModTime().UnixMilli()})
	}
	sort.Slice(snapshots, func(i, j int) bool { return snapshots[i].CreatedAt > snapshots[j].CreatedAt })
	return snapshots, nil
}

func (s *OpsService) CreateSnapshot() (OpsSnapshot, error) {
	xrayConfig, _ := s.settingService.GetXrayConfigTemplate()
	singboxConfig, _ := os.ReadFile(singbox.ConfigPath())
	env, _ := nginx.Detect()
	httpConf, _ := os.ReadFile(env.HTTPConfPath())
	sniConf, _ := os.ReadFile(env.IncludePath)
	data := opsSnapshotData{
		Version:    config.GetPanelVersion(),
		CreatedAt:  time.Now().UnixMilli(),
		XrayConfig: xrayConfig,
		Singbox:    string(singboxConfig),
		NginxHTTP:  string(httpConf),
		NginxSNI:   string(sniConf),
	}
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return OpsSnapshot{}, err
	}
	if err := os.MkdirAll(snapshotDir(), 0o755); err != nil {
		return OpsSnapshot{}, err
	}
	name := fmt.Sprintf("snapshot-%d.json", data.CreatedAt)
	if err := os.WriteFile(filepath.Join(snapshotDir(), name), encoded, 0o600); err != nil {
		return OpsSnapshot{}, err
	}
	s.logAction("snapshot.create", name)
	s.pruneSnapshots(20)
	return OpsSnapshot{Name: name, Size: int64(len(encoded)), CreatedAt: data.CreatedAt}, nil
}

// AutoSnapshot keeps a rollback point before a configuration apply.
func (s *OpsService) AutoSnapshot() {
	_, _ = s.CreateSnapshot()
}

// pruneSnapshots keeps the newest snapshots and removes the rest.
func (s *OpsService) pruneSnapshots(keep int) {
	entries, err := s.Snapshots()
	if err != nil {
		return
	}
	for i := keep; i < len(entries); i++ {
		_ = os.Remove(filepath.Join(snapshotDir(), entries[i].Name))
	}
}

func (s *OpsService) RestoreSnapshot(name string) error {
	if !strings.HasPrefix(name, "snapshot-") || !strings.HasSuffix(name, ".json") || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid snapshot name")
	}
	encoded, err := os.ReadFile(filepath.Join(snapshotDir(), name))
	if err != nil {
		return err
	}
	var data opsSnapshotData
	if err := json.Unmarshal(encoded, &data); err != nil {
		return err
	}
	if data.XrayConfig != "" {
		db := database.GetDB()
		var setting model.Setting
		err := db.Where("key = ?", "xrayTemplateConfig").First(&setting).Error
		if err != nil {
			db.Create(&model.Setting{Key: "xrayTemplateConfig", Value: data.XrayConfig})
		} else {
			db.Model(&setting).Update("value", data.XrayConfig)
		}
	}
	if data.Singbox != "" {
		if err := singbox.WriteConfig([]byte(data.Singbox)); err != nil {
			return err
		}
		manager := singbox.GetManager()
		_ = manager.Stop()
		if err := manager.EnsureRunning(); err != nil {
			s.logAction("snapshot.restore", name+" (sing-box reload: "+err.Error()+")")
		}
	}
	if data.XrayConfig != "" {
		_ = s.serverService.RestartXrayService()
	}
	env, _ := nginx.Detect()
	if data.NginxHTTP != "" {
		if err := os.WriteFile(env.HTTPConfPath(), []byte(data.NginxHTTP), 0o644); err != nil {
			return err
		}
	}
	if data.NginxSNI != "" {
		if err := os.WriteFile(env.IncludePath, []byte(data.NginxSNI), 0o644); err != nil {
			return err
		}
	}
	if (data.NginxHTTP != "" || data.NginxSNI != "") && env.Binary != "" {
		_ = (&nginx.Manager{}).Reload(context.Background(), env)
	}
	s.logAction("snapshot.restore", name)
	return nil
}

func (s *OpsService) DeleteSnapshot(name string) error {
	if !strings.HasPrefix(name, "snapshot-") || !strings.HasSuffix(name, ".json") || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid snapshot name")
	}
	if err := os.Remove(filepath.Join(snapshotDir(), name)); err != nil {
		return err
	}
	s.logAction("snapshot.delete", name)
	return nil
}

func (s *OpsService) SnapshotPath(name string) (string, error) {
	if !strings.HasPrefix(name, "snapshot-") || !strings.HasSuffix(name, ".json") || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid snapshot name")
	}
	return filepath.Join(snapshotDir(), name), nil
}

func (s *OpsService) Audit(limit int) []model.AuditLog {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	var entries []model.AuditLog
	database.GetDB().Order("id desc").Limit(limit).Find(&entries)
	return entries
}

func (s *OpsService) Webhook() string {
	return s.getSetting("opsAlertWebhook")
}

func (s *OpsService) SetWebhook(url string) error {
	if url != "" && !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("webhook must start with http:// or https://")
	}
	return s.setSetting("opsAlertWebhook", strings.TrimSpace(url))
}

var monitorState struct {
	mu   sync.Mutex
	down bool
}

// MonitorURL is the public health-check target, usually the tunnel hostname.
func (s *OpsService) MonitorURL() string {
	return s.getSetting("opsMonitorURL")
}

func (s *OpsService) SetMonitorURL(url string) error {
	url = strings.TrimSpace(url)
	if url != "" && !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("monitor URL must start with http:// or https://")
	}
	return s.setSetting("opsMonitorURL", url)
}

func (s *OpsService) SendAlert(text string) error {
	url := s.Webhook()
	if url == "" {
		return fmt.Errorf("webhook is not configured")
	}
	payload, _ := json.Marshal(map[string]string{"text": text})
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(string(payload)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned %d", resp.StatusCode)
	}
	return nil
}

// CheckMonitor probes the public URL and alerts only on state changes.
func (s *OpsService) CheckMonitor(ctx context.Context) {
	url := s.MonitorURL()
	if url == "" {
		return
	}
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return
	}
	down := false
	status := 0
	if err == nil {
		resp, reqErr := client.Do(req)
		if reqErr != nil {
			down = true
		} else {
			status = resp.StatusCode
			resp.Body.Close()
			down = status >= 500
		}
	}
	monitorState.mu.Lock()
	changed := down != monitorState.down
	monitorState.down = down
	monitorState.mu.Unlock()
	if !changed {
		return
	}
	if down {
		_ = s.SendAlert(fmt.Sprintf("xs-ui monitor DOWN: %s (status %d)", url, status))
		s.logAction("monitor.down", url)
		return
	}
	_ = s.SendAlert(fmt.Sprintf("xs-ui monitor UP: %s", url))
	s.logAction("monitor.up", url)
}

func (s *OpsService) TestWebhook() error {
	url := s.Webhook()
	if url == "" {
		return fmt.Errorf("webhook is not configured")
	}
	payload, _ := json.Marshal(map[string]string{"text": "xs-ui alert test"})
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(string(payload)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned %d", resp.StatusCode)
	}
	s.logAction("alert.test", url)
	return nil
}

func (s *OpsService) Topology() []OpsTopology {
	entries := make([]OpsTopology, 0, 8)
	var front model.NginxFront
	if err := database.GetDB().First(&front).Error; err == nil {
		internal := fmt.Sprintf("127.0.0.1:%d", front.InternalTLSPort)
		if front.PanelDomain != "" {
			entries = append(entries, OpsTopology{Domain: front.PanelDomain, Backend: internal, Kind: "panel", Enabled: front.Enable})
		}
		if front.SubDomain != "" {
			entries = append(entries, OpsTopology{Domain: front.SubDomain, Backend: internal + front.SubPath, Kind: "subscription", Enabled: front.Enable})
		}
		fallback := front.FallbackUpstr
		if fallback == "" {
			fallback = front.FallbackRoot
		}
		if fallback == "" {
			fallback = "return 444"
		}
		entries = append(entries, OpsTopology{Domain: "* (fallback)", Backend: fallback, Kind: front.Mode, Enabled: front.Enable})
	}
	var routes []model.NginxRoute
	database.GetDB().Order("domain").Find(&routes)
	for _, route := range routes {
		entries = append(entries, OpsTopology{Domain: route.Domain, Backend: route.Backend, Kind: route.Kind, Enabled: route.Enable})
	}
	return entries
}

func (s *OpsService) getSetting(key string) string {
	var setting model.Setting
	if err := database.GetDB().Where("key = ?", key).First(&setting).Error; err != nil {
		return ""
	}
	return setting.Value
}

func (s *OpsService) setSetting(key, value string) error {
	db := database.GetDB()
	var setting model.Setting
	err := db.Where("key = ?", key).First(&setting).Error
	if err != nil {
		return db.Create(&model.Setting{Key: key, Value: value}).Error
	}
	return db.Model(&setting).Update("value", value).Error
}

func (s *OpsService) panelPort() int {
	port, err := s.settingService.GetPort()
	if err != nil {
		return 0
	}
	return port
}

func (s *OpsService) subPort() int {
	port, err := s.settingService.GetSubPort()
	if err != nil {
		return 0
	}
	return port
}

func (s *OpsService) listen() string {
	listen, err := s.settingService.GetListen()
	if err != nil || listen == "" {
		return "0.0.0.0"
	}
	return listen
}

func coreCheck(name, pattern string, running bool) OpsCheck {
	title := name
	switch name {
	case "xray":
		title = "Xray"
	case "sing-box":
		title = "Sing-box"
	case "nginx":
		title = "Nginx"
	}
	if running {
		return OpsCheck{Level: "ok", Title: title, Detail: "Running"}
	}
	return OpsCheck{Level: "warn", Title: title, Detail: "Not running"}
}

func processRunning(pattern string) bool {
	out, err := exec.CommandContext(context.Background(), "ps", "-ef").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, pattern) && !strings.Contains(line, "grep") && !strings.Contains(line, "ps -ef") {
			return true
		}
	}
	return false
}

func opsListenOverlaps(a, b string) bool {
	any := func(value string) bool { return value == "" || value == "0.0.0.0" || value == "::" || value == "*" }
	return any(a) || any(b) || a == b
}

func firstCertFile(stream string) string {
	var payload struct {
		TLSSettings struct {
			Certificates []struct {
				CertificateFile string `json:"certificateFile"`
			} `json:"certificates"`
		} `json:"tlsSettings"`
	}
	if err := json.Unmarshal([]byte(stream), &payload); err != nil {
		return ""
	}
	if len(payload.TLSSettings.Certificates) == 0 {
		return ""
	}
	return payload.TLSSettings.Certificates[0].CertificateFile
}

func readCertificate(owner, path string) OpsCert {
	cert := OpsCert{Owner: owner, Path: path}
	encoded, err := os.ReadFile(path)
	if err != nil {
		cert.Error = err.Error()
		return cert
	}
	block, _ := pem.Decode(encoded)
	if block == nil {
		cert.Error = "not a PEM certificate"
		return cert
	}
	parsed, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		cert.Error = err.Error()
		return cert
	}
	cert.Subject = parsed.Subject.CommonName
	cert.Issuer = parsed.Issuer.CommonName
	cert.NotAfter = parsed.NotAfter.Format(time.RFC3339)
	cert.Days = int(time.Until(parsed.NotAfter).Hours() / 24)
	return cert
}

func tailFile(path string, lines int) []string {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	parts := strings.Split(strings.TrimRight(string(encoded), "\n"), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	return parts
}

func snapshotDir() string {
	return filepath.Join(config.GetDBFolderPath(), "snapshots")
}
