package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/nginx"
)

// NginxService manages the optional 443 SNI front and its SNI routes.
type NginxService struct{}

// NginxStatusView is what the Nginx page header renders.
type NginxStatusView struct {
	Installed     bool   `json:"installed" example:"true"`
	Running       bool   `json:"running" example:"true"`
	Version       string `json:"version" example:"nginx/1.24.0"`
	ConfPath      string `json:"confPath"`
	TestOK        bool   `json:"testOk" example:"true"`
	TestOutput    string `json:"testOutput"`
	IncludeOK     bool   `json:"includeOk" example:"true"`
	HTTPConfPath  string `json:"httpConfPath"`
	StreamInclude string `json:"streamInclude"`
	RouteCount    int    `json:"routeCount" example:"3"`
	PanelCertFile string `json:"panelCertFile"`
	PanelKeyFile  string `json:"panelKeyFile"`
}

// DefaultFront is the single-row configuration used before the first save.
func DefaultFront() model.NginxFront {
	return model.NginxFront{
		Id: 1, Enable: false, HTTPPort: 80, HTTPSPort: 443, InternalTLSPort: 8443,
		SubPath: "/sub/", FallbackRoot: "/var/www/html", HSTS: true,
	}
}

// GetFront loads the single front row, creating the defaults on first use, and
// points an empty row at the best certificate this host already has.
func (s *NginxService) GetFront() (model.NginxFront, error) {
	var row model.NginxFront
	err := database.GetDB().First(&row, 1).Error
	if err != nil {
		row = DefaultFront()
		if createErr := database.GetDB().Create(&row).Error; createErr != nil {
			return row, createErr
		}
	}
	s.fillFrontCertificate(&row)
	return row, nil
}

// fillFrontCertificate lets an empty front inherit a certificate the panel
// manages: both paths come from one pair so a cert never meets a wrong key.
func (s *NginxService) fillFrontCertificate(front *model.NginxFront) {
	if strings.TrimSpace(front.CertFile) != "" && strings.TrimSpace(front.KeyFile) != "" {
		return
	}
	if pair, ok := PreferredCertificate(front.PanelDomain, front.SubDomain); ok {
		front.CertFile, front.KeyFile = pair.CertFile, pair.KeyFile
	}
}

// importHandWrittenFront carries the hand-written 80/443 server blocks and their
// certificate into the front while nginx.conf does not load the generated file.
func importHandWrittenFront(front *model.NginxFront) {
	if front == nil || front.Mode != "http" || strings.TrimSpace(front.ExtraSites) != "" {
		return
	}
	// A configured panel or subscription domain means the panel generates that
	// vhost itself, so importing the hand-written copy would only shadow it.
	if strings.TrimSpace(front.PanelDomain) != "" || strings.TrimSpace(front.SubDomain) != "" {
		return
	}
	env, err := nginx.Detect()
	if err != nil {
		return
	}
	conf, err := os.ReadFile(env.ConfPath)
	if err != nil || nginx.HasFrontInclude(string(conf), env.HTTPConfPath()) {
		return
	}
	dump, err := (&nginx.Manager{}).Dump(context.Background(), env)
	if err != nil {
		return
	}
	blocks := nginx.FrontBlocks(dump, frontPort(front.HTTPPort, 80), frontPort(front.HTTPSPort, 443))
	if len(blocks) == 0 {
		return
	}
	front.ExtraSites = "# imported from nginx.conf by xs-ui; the original blocks stay as fallback\n\n" +
		strings.Join(blocks, "\n\n")
	if strings.TrimSpace(front.CertFile) == "" && strings.TrimSpace(front.KeyFile) == "" {
		if cert, key := nginx.BlockCertificate(blocks); cert != "" && key != "" {
			front.CertFile, front.KeyFile = cert, key
		}
	}
}

func frontPort(configured, fallback int) int {
	if configured > 0 {
		return configured
	}
	return fallback
}

// SaveFront persists the front row and applies it when enabled.
func (s *NginxService) SaveFront(front *model.NginxFront) (model.NginxFront, error) {
	if front == nil {
		return model.NginxFront{}, fmt.Errorf("front settings are required")
	}
	front.Id = 1
	if root := strings.TrimSpace(front.FallbackRoot); strings.HasPrefix(root, "http://") || strings.HasPrefix(root, "https://") {
		front.FallbackRoot = ""
		if strings.TrimSpace(front.FallbackUpstr) == "" {
			front.FallbackUpstr = root
		}
	}
	if front.Enable {
		importHandWrittenFront(front)
		s.fillFrontCertificate(front)
	}
	// A custom server config already states the real fallback and certificate, so
	// the form mirrors it instead of showing empty fields the apply ignores.
	hints := nginx.ParseSiteHints(front.ExtraSites)
	if hints.FallbackUpstream != "" {
		front.FallbackUpstr = hints.FallbackUpstream
	}
	if hints.FallbackRoot != "" {
		front.FallbackRoot = hints.FallbackRoot
	}
	if front.CertFile == "" {
		front.CertFile = hints.CertFile
	}
	if front.KeyFile == "" {
		front.KeyFile = hints.KeyFile
	}
	if err := nginx.ValidateExtraSites(front.ExtraSites); err != nil {
		return *front, err
	}
	if err := nginx.Validate(*front); err != nil {
		return *front, err
	}
	if front.Mode == "http" {
		var count int64
		if err := database.GetDB().Model(&model.NginxRoute{}).Where("enable = ? AND kind <> ?", true, "http").Count(&count).Error; err != nil {
			return *front, err
		}
		if count > 0 {
			return *front, fmt.Errorf("http mode cannot serve enabled TCP/SNI routes; disable them first")
		}
	}
	db := database.GetDB()
	if err := db.Save(front).Error; err != nil {
		return *front, err
	}
	if front.Enable {
		if _, err := s.Apply(); err != nil {
			return *front, err
		}
	}
	return *front, nil
}

// ListRoutes returns the explicit SNI routes in id order.
func (s *NginxService) ListRoutes() ([]model.NginxRoute, error) {
	var rows []model.NginxRoute
	err := database.GetDB().Order("domain ASC").Find(&rows).Error
	return rows, err
}

// AddRoute creates one explicit SNI route.
func (s *NginxService) AddRoute(route *model.NginxRoute) (*model.NginxRoute, error) {
	route.Id = 0
	if err := validateRoute(route); err != nil {
		return nil, err
	}
	route.Enable = true
	if err := database.GetDB().Create(route).Error; err != nil {
		return nil, err
	}
	if err := s.applyIfEnabled(); err != nil {
		database.GetDB().Delete(route)
		return nil, err
	}
	return route, nil
}

// UpdateRoute replaces the editable fields of one route.
func (s *NginxService) UpdateRoute(id int, route *model.NginxRoute) (*model.NginxRoute, error) {
	if err := validateRoute(route); err != nil {
		return nil, err
	}
	route.Id = id
	if err := database.GetDB().Model(&model.NginxRoute{}).Where("id = ?", id).Select([]string{"domain", "backend", "kind", "root", "cert_file", "key_file", "locations", "note", "enable"}).Updates(route).Error; err != nil {
		return nil, err
	}
	if err := s.applyIfEnabled(); err != nil {
		return nil, err
	}
	return route, nil
}

// DeleteRoute removes one route.
func (s *NginxService) DeleteRoute(id int) error {
	if err := database.GetDB().Delete(&model.NginxRoute{}, id).Error; err != nil {
		return err
	}
	return s.applyIfEnabled()
}

// SetRouteEnable toggles one route.
func (s *NginxService) SetRouteEnable(id int, enable bool) error {
	if err := database.GetDB().Model(&model.NginxRoute{}).Where("id = ?", id).Update("enable", enable).Error; err != nil {
		return err
	}
	return s.applyIfEnabled()
}

// EffectiveRoutes merges explicit rows with the front domains declared on
// TCP sing-box inbounds; explicit rows win on a domain clash.
func (s *NginxService) EffectiveRoutes() ([]model.NginxRoute, error) {
	explicit, err := s.ListRoutes()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]model.NginxRoute, 0, len(explicit))
	for _, route := range explicit {
		seen[strings.ToLower(route.Domain)] = true
		out = append(out, route)
	}
	var inbounds []model.SingboxInbound
	if err := database.GetDB().Where("front_domain <> '' AND enable = ?", true).Find(&inbounds).Error; err != nil {
		return nil, err
	}
	for _, inbound := range inbounds {
		if !tcpProtocol(inbound.Protocol) || inbound.Port <= 0 {
			continue
		}
		// A wildcard listener is already exposed directly; an SNI route would
		// duplicate its address in the stream map.
		if inbound.Listen != "" && inbound.Listen != "127.0.0.1" && inbound.Listen != "::1" {
			continue
		}
		domain := strings.ToLower(strings.TrimSpace(inbound.FrontDomain))
		if domain == "" || seen[domain] {
			continue
		}
		// front_domain doubles as the share-link host, so it is commonly the
		// server's public IP. An IP is not an SNI route: adding it would send
		// every direct IP:443 probe to this inbound instead of the fallback.
		if net.ParseIP(strings.Trim(domain, "[]")) != nil {
			continue
		}
		host := inbound.Listen
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		backend := fmt.Sprintf("%s:%d", host, inbound.Port)
		seen[domain] = true
		out = append(out, model.NginxRoute{
			Domain: inbound.FrontDomain, Backend: backend,
			Kind: "inbound", Note: inbound.Tag, Enable: true,
		})
	}
	return out, nil
}

// Apply renders and reloads nginx; the front must be enabled first.
func (s *NginxService) Apply() (nginx.Applied, error) {
	env, err := nginx.Detect()
	if err != nil {
		return nginx.Applied{}, err
	}
	(&OpsService{}).AutoSnapshot()
	front, err := s.GetFront()
	if err != nil {
		return nginx.Applied{}, err
	}
	if !front.Enable {
		return nginx.Applied{}, fmt.Errorf("the 443 front is disabled; enable it first")
	}
	if err := nginx.ValidateExtraSites(front.ExtraSites); err != nil {
		return nginx.Applied{}, err
	}
	data, err := s.frontData(front)
	if err != nil {
		return nginx.Applied{}, err
	}
	manager := &nginx.Manager{}
	return manager.Apply(context.Background(), env, data)
}

// Remove deletes the managed files and reloads nginx.
func (s *NginxService) Remove() error {
	env, err := nginx.Detect()
	if err != nil {
		return err
	}
	if err := (&nginx.Manager{}).Remove(context.Background(), env); err != nil {
		return err
	}
	// A later apply must not silently rebuild the config the user just removed.
	return database.GetDB().Model(&model.NginxFront{}).Where("id = ?", 1).Update("enable", false).Error
}

// Preview renders both files without writing anything.
func (s *NginxService) Preview() (map[string]string, error) {
	front, err := s.GetFront()
	if err != nil {
		return nil, err
	}
	data, err := s.frontData(front)
	if err != nil {
		return nil, err
	}
	httpConf, err := nginx.RenderHTTP(data)
	if err != nil {
		return nil, err
	}
	streamConf, err := nginx.RenderStream(data)
	if err != nil {
		return nil, err
	}
	return map[string]string{"http": httpConf, "stream": streamConf}, nil
}

// nginxHTTP2Legacy reports whether nginx needs the legacy listen http2 flag.
func nginxHTTP2Legacy() bool {
	env, err := nginx.Detect()
	if err != nil {
		return true
	}
	out, err := exec.CommandContext(context.Background(), env.Binary, "-v").CombinedOutput()
	if err != nil {
		return true
	}
	text := string(out)
	idx := strings.Index(text, "nginx/")
	if idx < 0 {
		return true
	}
	var major, minor, patch int
	if _, err := fmt.Sscanf(text[idx+len("nginx/"):], "%d.%d.%d", &major, &minor, &patch); err != nil {
		return true
	}
	if major != 1 {
		return major < 1
	}
	if minor != 25 {
		return minor < 25
	}
	return patch < 1
}

// Status reports nginx facts and the managed file locations.
func (s *NginxService) Status() NginxStatusView {
	view := NginxStatusView{}
	// The front's effective pair is what the panel serves on 443, so every page
	// that offers "use panel certificate" offers those exact files.
	if front, err := s.GetFront(); err == nil {
		view.PanelCertFile, view.PanelKeyFile = front.CertFile, front.KeyFile
	}
	routes, err := s.EffectiveRoutes()
	if err == nil {
		view.RouteCount = len(routes)
	}
	env, err := nginx.Detect()
	if err != nil {
		view.HTTPConfPath = "/etc/nginx/conf.d/xs-ui-front-http.conf"
		view.StreamInclude = "/etc/nginx/xs-ui-stream.conf"
		return view
	}
	status := (&nginx.Manager{}).Inspect(context.Background(), env)
	view.Installed = status.Installed
	view.Running = status.Running
	view.Version = status.Version
	view.ConfPath = status.ConfPath
	view.TestOK = status.TestOK
	view.TestOutput = status.TestOutput
	view.IncludeOK = status.IncludeOK
	view.HTTPConfPath = env.HTTPConfPath()
	view.StreamInclude = env.IncludePath
	return view
}

func (s *NginxService) applyIfEnabled() error {
	front, err := s.GetFront()
	if err != nil {
		return err
	}
	if !front.Enable {
		return nil
	}
	_, err = s.Apply()
	return err
}

func (s *NginxService) frontData(front model.NginxFront) (nginx.FrontData, error) {
	setting := &SettingService{}
	port, err := setting.GetPort()
	if err != nil {
		return nginx.FrontData{}, err
	}
	listen, _ := setting.GetListen()
	if listen == "" || listen == "0.0.0.0" || listen == "::" {
		listen = "127.0.0.1"
	}
	subPort, err := setting.GetSubPort()
	if err != nil {
		return nginx.FrontData{}, err
	}
	subListen, _ := setting.GetSubListen()
	if subListen == "" || subListen == "0.0.0.0" || subListen == "::" {
		subListen = "127.0.0.1"
	}
	subPath, _ := setting.GetSubPath()
	if subPath == "" {
		subPath = "/sub/"
	}
	certFile := front.CertFile
	if certFile == "" {
		certFile, _ = setting.GetCertFile()
	}
	keyFile := front.KeyFile
	if keyFile == "" {
		keyFile, _ = setting.GetKeyFile()
	}
	front.CertFile, front.KeyFile = certFile, keyFile
	routes, err := s.EffectiveRoutes()
	if err != nil {
		return nginx.FrontData{}, err
	}
	panelTLS := certFile != "" && keyFile != ""
	return nginx.FrontData{
		Front: front, PanelHost: listen, PanelPort: port, PanelTLS: panelTLS,
		SubHost: subListen, SubPort: subPort, SubPath: subPath,
		Routes: routes, ACMEWebroot: front.FallbackRoot,
		HTTP2Legacy: nginxHTTP2Legacy(),
	}, nil
}

func validateRoute(route *model.NginxRoute) error {
	if route == nil {
		return fmt.Errorf("route is required")
	}
	route.Domain = strings.TrimSpace(route.Domain)
	route.Backend = strings.TrimSpace(route.Backend)
	route.Kind = strings.TrimSpace(route.Kind)
	if route.Kind == "" {
		route.Kind = "custom"
	}
	if route.Domain == "" {
		return fmt.Errorf("domain is required")
	}
	if strings.ContainsAny(route.Domain, " /;{}") {
		return fmt.Errorf("domain must be a plain hostname")
	}
	if route.Backend == "" && route.Kind != "http" {
		return fmt.Errorf("backend must be host:port")
	}
	if strings.ContainsAny(route.Backend, " ;{}") {
		return fmt.Errorf("backend must be host:port")
	}
	route.Root = strings.TrimSpace(route.Root)
	if route.Kind == "http" && route.Backend == "" && route.Root == "" && strings.TrimSpace(route.Locations) == "" {
		return fmt.Errorf("http route needs a backend, root or locations")
	}
	if strings.TrimSpace(route.Locations) != "" {
		if route.Kind != "http" {
			return fmt.Errorf("locations are only supported on http routes")
		}
		var locations []struct {
			Path   string `json:"path"`
			Target string `json:"target"`
			Root   string `json:"root"`
			Match  string `json:"match"`
		}
		if err := json.Unmarshal([]byte(route.Locations), &locations); err != nil {
			return fmt.Errorf("locations must be a JSON array of {path, target|root, match}")
		}
		for _, location := range locations {
			if !strings.HasPrefix(location.Path, "/") {
				return fmt.Errorf("location path must start with /")
			}
			switch location.Match {
			case "", "prefix", "exact", "regex":
			default:
				return fmt.Errorf("location match must be prefix, exact or regex")
			}
			if strings.ContainsAny(location.Path+location.Target, " ;{}") {
				return fmt.Errorf("location path or target contains invalid characters")
			}
			if location.Root == "" && !strings.HasPrefix(location.Target, "http://") && !strings.HasPrefix(location.Target, "https://") {
				return fmt.Errorf("location target must be an http(s) URL")
			}
		}
	}
	return nil
}

func tcpProtocol(protocol string) bool {
	switch protocol {
	case "vless", "vmess", "trojan", "shadowsocks", "socks", "http", "snell", "shadowtls", "anytls", "naive":
		return true
	}
	return false
}
