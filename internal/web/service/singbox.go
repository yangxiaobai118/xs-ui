package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/logger"
	"github.com/yangxiaobai118/xs-ui/v3/internal/singbox"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/common"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"

	"golang.org/x/crypto/curve25519"
	"gorm.io/gorm"
)

// singboxStatsAddress is the loopback clash_api listener every generated
// config enables; official release builds do not ship the v2ray stats API.
func singboxStatsAddress() string {
	if override := strings.TrimSpace(os.Getenv("XSUI_SINGBOX_STATS_LISTEN")); override != "" {
		return override
	}
	return "127.0.0.1:9090"
}

// singboxApply is the process boundary; tests replace it to observe configs.
var singboxApply = func(data []byte) error {
	_, err := singbox.GetManager().Apply(data)
	singbox.GetManager().SetStatsAddr("127.0.0.1:10086")
	return err
}

// singboxInstalled reports whether the release binary is on disk.
var singboxInstalled = func() bool {
	_, err := os.Stat(singbox.BinPath())
	return err == nil
}

// SingboxService owns the sing-box inbounds, their clients and the sidecar.
type SingboxService struct{}

// SingboxInboundView pairs an inbound with its recorded traffic counters.
type SingboxInboundView struct {
	model.SingboxInbound
	ClientCount int   `json:"clientCount" example:"2"`
	Up          int64 `json:"up" example:"0"`
	Down        int64 `json:"down" example:"0"`
}

// SingboxStatusView is what the page header renders.
type SingboxStatusView struct {
	Installed  bool   `json:"installed" example:"true"`
	Configured bool   `json:"configured" example:"true"`
	Running    bool   `json:"running" example:"true"`
	Pid        int    `json:"pid" example:"1234"`
	Version    string `json:"version" example:"1.13.0"`
	ConfigPath string `json:"configPath"`
	LogPath    string `json:"logPath"`
	StatsAddr  string `json:"statsAddr" example:"127.0.0.1:9090"`
	StartedAt  int64  `json:"startedAt" example:"1700000000"`
	LastError  string `json:"lastError"`
	// Panel certificate paths are the fallback for TLS inbounds without files.
	PanelCertFile string `json:"panelCertFile"`
	PanelKeyFile  string `json:"panelKeyFile"`
}

// ListInbounds returns every row in id order.
func (s *SingboxService) ListInbounds() ([]model.SingboxInbound, error) {
	var rows []model.SingboxInbound
	err := database.GetDB().Order("id ASC").Find(&rows).Error
	return rows, err
}

// GetInbound loads one row by id.
func (s *SingboxService) GetInbound(id int) (*model.SingboxInbound, error) {
	var row model.SingboxInbound
	if err := database.GetDB().First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// warnGrpcServiceName flags names the core may reject; save still succeeds.
func warnGrpcServiceName(in *model.SingboxInbound) {
	if in.Network == "grpc" && strings.Contains(in.GrpcServiceName, "/") {
		logger.Warning("sing-box gRPC service name contains '/', the core may reject it:", in.GrpcServiceName)
	}
}

// AddInbound validates, saves and applies an inbound; a failed apply rolls
// the row back so the database never advertises a config the core rejected.
func (s *SingboxService) AddInbound(in *model.SingboxInbound) (*model.SingboxInbound, error) {
	if in == nil {
		return nil, common.NewError("inbound is required")
	}
	in.Id = 0
	in.Tag = strings.TrimSpace(in.Tag)
	if err := singbox.ValidateInbound(in); err != nil {
		return nil, err
	}
	warnGrpcServiceName(in)
	if err := s.ensureTagFree(in.Tag, 0); err != nil {
		return nil, err
	}
	if err := s.ensurePortFree(in, 0); err != nil {
		return nil, err
	}
	in.Enable = true
	db := database.GetDB()
	if err := db.Create(in).Error; err != nil {
		return nil, err
	}
	if err := s.Apply(); err != nil {
		db.Delete(in)
		return nil, err
	}
	return in, nil
}

// UpdateInbound replaces the editable fields and re-applies the core.
func (s *SingboxService) UpdateInbound(id int, in *model.SingboxInbound) (*model.SingboxInbound, error) {
	existing, err := s.GetInbound(id)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, common.NewError("inbound is required")
	}
	in.Id = id
	in.Tag = strings.TrimSpace(in.Tag)
	in.CreatedAt = existing.CreatedAt
	in.Enable = existing.Enable
	if err := singbox.ValidateInbound(in); err != nil {
		return nil, err
	}
	warnGrpcServiceName(in)
	if err := s.ensureTagFree(in.Tag, id); err != nil {
		return nil, err
	}
	if err := s.ensurePortFree(in, id); err != nil {
		return nil, err
	}
	columns := []string{
		"tag", "protocol", "listen", "port", "front_domain", "front_port", "security", "network", "path",
		"host_header", "sni", "alpn", "tls_id", "cert_file", "key_file", "reality_dest", "reality_private_key",
		"reality_short_ids", "method", "password", "up_mbps", "down_mbps", "obfs_type",
		"obfs_password", "congestion_control", "zero_rtt", "handshake_server", "handshake_port",
		"version", "wildcard_sni", "strict_mode", "tun_address", "tun_mtu", "tun_stack",
		"cloudflared_token", "direct_network", "settings", "padding_mode", "padding_scheme",
	}
	if err := database.GetDB().Model(&model.SingboxInbound{}).Where("id = ?", id).Select(columns).Updates(in).Error; err != nil {
		return nil, err
	}
	if err := s.Apply(); err != nil {
		return nil, err
	}
	return s.GetInbound(id)
}

// SetInboundEnable toggles an inbound without deleting it.
func (s *SingboxService) SetInboundEnable(id int, enable bool) error {
	if err := database.GetDB().Model(&model.SingboxInbound{}).Where("id = ?", id).Update("enable", enable).Error; err != nil {
		return err
	}
	return s.Apply()
}

const maxSingboxBulkInboundIDs = 1000

func normalizeSingboxBulkIDs(ids []int) ([]int, error) {
	if len(ids) == 0 {
		return nil, common.NewError("inbound ids are required")
	}
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, common.NewErrorf("invalid sing-box inbound id %d", id)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) > maxSingboxBulkInboundIDs {
			return nil, common.NewErrorf("too many sing-box inbounds: limit is %d", maxSingboxBulkInboundIDs)
		}
	}
	return out, nil
}

type SingboxBulkResult struct {
	Affected int   `json:"affected"`
	Missing  []int `json:"missing,omitempty"`
}

func splitExistingSingboxInboundIDs(ids, existing []int) (found, missing []int) {
	have := make(map[int]struct{}, len(existing))
	for _, id := range existing {
		have[id] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := have[id]; ok {
			found = append(found, id)
		} else {
			missing = append(missing, id)
		}
	}
	return found, missing
}

func (s *SingboxService) existingInboundIDs(ids []int) ([]int, []int, error) {
	var found []int
	if err := database.GetDB().Model(&model.SingboxInbound{}).
		Where("id IN ?", ids).
		Order("id").
		Pluck("id", &found).Error; err != nil {
		return nil, nil, err
	}
	found, missing := splitExistingSingboxInboundIDs(ids, found)
	return found, missing, nil
}

// BulkSetInboundEnable toggles several inbounds and re-applies the core once.
func (s *SingboxService) BulkSetInboundEnable(ids []int, enable bool) (SingboxBulkResult, error) {
	normalized, err := normalizeSingboxBulkIDs(ids)
	if err != nil {
		return SingboxBulkResult{}, err
	}
	found, missing, err := s.existingInboundIDs(normalized)
	if err != nil {
		return SingboxBulkResult{}, err
	}
	result := SingboxBulkResult{Missing: missing}
	if len(found) == 0 {
		return result, nil
	}
	if err := database.GetDB().Model(&model.SingboxInbound{}).Where("id IN ?", found).Update("enable", enable).Error; err != nil {
		return result, err
	}
	if err := s.Apply(); err != nil {
		return result, err
	}
	result.Affected = len(found)
	return result, nil
}

// BulkDeleteInbounds removes several inbounds and their clients, then re-applies once.
func (s *SingboxService) BulkDeleteInbounds(ids []int) (SingboxBulkResult, error) {
	normalized, err := normalizeSingboxBulkIDs(ids)
	if err != nil {
		return SingboxBulkResult{}, err
	}
	found, missing, err := s.existingInboundIDs(normalized)
	if err != nil {
		return SingboxBulkResult{}, err
	}
	result := SingboxBulkResult{Missing: missing}
	if len(found) == 0 {
		return result, nil
	}
	if err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("inbound_id IN ?", found).Delete(&model.SingboxClient{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", found).Delete(&model.SingboxInbound{}).Error
	}); err != nil {
		return result, err
	}
	if err := s.Apply(); err != nil {
		return result, err
	}
	result.Affected = len(found)
	return result, nil
}

// DeleteInbound removes an inbound and its clients, then re-applies the core.
func (s *SingboxService) DeleteInbound(id int) error {
	db := database.GetDB()
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("inbound_id = ?", id).Delete(&model.SingboxClient{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.SingboxInbound{}, id).Error
	}); err != nil {
		return err
	}
	return s.Apply()
}

// CollectTraffic folds per-user byte deltas into the sing-box client rows and
// the shared client_traffics counter. The shared row is the panel-wide quota
// source, so sing-box usage participates in the normal client quota and
// subscription traffic reporting instead of living only on the sidecar.
func (s *SingboxService) CollectTraffic() {
	deltas, online := singbox.CollectClashTrafficAndOnline(singboxStatsAddress())
	shared := make(map[string][2]int64)
	db := database.GetDB()
	for key, delta := range deltas {
		if delta[0] == 0 && delta[1] == 0 {
			continue
		}
		if strings.HasPrefix(key, "inbound:") {
			// Clash metadata has no user; attribute the inbound's bytes to its
			// enabled clients, split evenly when more than one exists.
			var inbound model.SingboxInbound
			if err := db.Where("tag = ?", strings.TrimPrefix(key, "inbound:")).First(&inbound).Error; err != nil {
				continue
			}
			var clients []model.SingboxClient
			db.Where("inbound_id = ? AND enable = ?", inbound.Id, true).Find(&clients)
			if len(clients) == 0 {
				continue
			}
			n := int64(len(clients))
			upShare, downShare := delta[0]/n, delta[1]/n
			for i := range clients {
				up, down := upShare, downShare
				if i == 0 {
					up += delta[0] % n
					down += delta[1] % n
				}
				db.Model(&model.SingboxClient{}).Where("id = ?", clients[i].Id).
					Updates(map[string]any{
						"up":   gorm.Expr("up + ?", up),
						"down": gorm.Expr("down + ?", down),
					})
				cur := shared[clients[i].Name]
				cur[0] += up
				cur[1] += down
				shared[clients[i].Name] = cur
			}
			continue
		}
		// A sing-box user name can be attached to several inbounds. Clash
		// reports the user total once, so split it across those rows instead of
		// adding the whole delta to every inbound row.
		var clients []model.SingboxClient
		db.Where("name = ?", key).Find(&clients)
		if len(clients) == 0 {
			continue
		}
		n := int64(len(clients))
		upShare, downShare := delta[0]/n, delta[1]/n
		for i := range clients {
			up, down := upShare, downShare
			if i == 0 {
				up += delta[0] % n
				down += delta[1] % n
			}
			db.Model(&model.SingboxClient{}).Where("id = ?", clients[i].Id).
				Updates(map[string]any{
					"up":   gorm.Expr("up + ?", up),
					"down": gorm.Expr("down + ?", down),
				})
		}
		cur := shared[key]
		cur[0] += delta[0]
		cur[1] += delta[1]
		shared[key] = cur
	}
	for name, delta := range shared {
		if err := s.addTrafficToSharedClient(name, delta[0], delta[1]); err != nil {
			logger.Warningf("sync sing-box traffic for %s: %v", name, err)
		}
	}
	s.recordOnline(db, online)
	s.reconcileClientQuotas()
}

func (s *SingboxService) recordOnline(db *gorm.DB, online []string) {
	emails := make(map[string]struct{}, len(online))
	for _, key := range online {
		if tag, ok := strings.CutPrefix(key, "inbound:"); ok {
			var inbound model.SingboxInbound
			if err := db.Where("tag = ?", tag).First(&inbound).Error; err != nil {
				continue
			}
			var clients []model.SingboxClient
			if err := db.Where("inbound_id = ? AND enable = ?", inbound.Id, true).Find(&clients).Error; err != nil {
				continue
			}
			for _, client := range clients {
				if name := strings.TrimSpace(client.Name); name != "" {
					emails[name] = struct{}{}
				}
			}
			continue
		}
		if key = strings.TrimSpace(key); key != "" {
			emails[key] = struct{}{}
		}
	}
	list := make([]string, 0, len(emails))
	for email := range emails {
		list = append(list, email)
	}
	if process := currentXrayProcess(); process != nil {
		process.RefreshExtraLocalOnline("singbox", list, time.Now().UnixMilli(), onlineGracePeriodMs)
	}
}

// addTrafficToSharedClient adds a sing-box delta to the panel's shared
// email-keyed counter. That row is what usedTraffic, subscriptions and the
// existing quota loop read.
func (s *SingboxService) addTrafficToSharedClient(name string, up, down int64) error {
	name = strings.TrimSpace(name)
	if name == "" || (up == 0 && down == 0) {
		return nil
	}
	db := database.GetDB()
	var rec model.ClientRecord
	if err := db.Where("email = ?", name).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	now := time.Now().UnixMilli()
	var ct xray.ClientTraffic
	err := db.Where("email = ?", name).First(&ct).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.Create(&xray.ClientTraffic{
			Email: name, Total: rec.TotalGB, ExpiryTime: rec.ExpiryTime,
			Enable: rec.Enable, Up: up, Down: down, LastOnline: now,
		}).Error
	}
	if err != nil {
		return err
	}
	return db.Model(&xray.ClientTraffic{}).Where("id = ?", ct.Id).
		Updates(map[string]any{
			"up":          gorm.Expr(database.ClampedAddExpr("up"), up),
			"down":        gorm.Expr(database.ClampedAddExpr("down"), down),
			"last_online": now,
		}).Error
}

// ListClients returns every client of one inbound in id order.
func (s *SingboxService) ListClients(inboundID int) ([]model.SingboxClient, error) {
	var rows []model.SingboxClient
	err := database.GetDB().Where("inbound_id = ?", inboundID).Order("id ASC").Find(&rows).Error
	return rows, err
}

// AddClient creates one credential row and re-applies the core.
func (s *SingboxService) AddClient(in *model.SingboxClient) (*model.SingboxClient, error) {
	inbound, err := s.GetInbound(in.InboundId)
	if err != nil {
		return nil, err
	}
	in.Id = 0
	in.Name = strings.TrimSpace(in.Name)
	if err := validateClientForProtocol(inbound, in); err != nil {
		return nil, err
	}
	if err := s.ensureClientNameFree(in.InboundId, in.Name, 0); err != nil {
		return nil, err
	}
	in.Enable = true
	if err := database.GetDB().Create(in).Error; err != nil {
		return nil, err
	}
	if err := s.Apply(); err != nil {
		database.GetDB().Delete(in)
		return nil, err
	}
	return in, nil
}

// UpdateClient replaces one credential row and re-applies the core.
func (s *SingboxService) UpdateClient(id int, in *model.SingboxClient) (*model.SingboxClient, error) {
	var existing model.SingboxClient
	if err := database.GetDB().First(&existing, id).Error; err != nil {
		return nil, err
	}
	inbound, err := s.GetInbound(existing.InboundId)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, common.NewError("client is required")
	}
	in.Id = id
	in.InboundId = existing.InboundId
	in.Name = strings.TrimSpace(in.Name)
	in.Enable = existing.Enable
	in.CreatedAt = existing.CreatedAt
	if err := validateClientForProtocol(inbound, in); err != nil {
		return nil, err
	}
	if err := s.ensureClientNameFree(existing.InboundId, in.Name, id); err != nil {
		return nil, err
	}
	columns := []string{"name", "uuid", "password", "flow", "expiry_time", "sub_id"}
	if err := database.GetDB().Model(&model.SingboxClient{}).Where("id = ?", id).Select(columns).Updates(in).Error; err != nil {
		return nil, err
	}
	if err := s.Apply(); err != nil {
		return nil, err
	}
	return in, nil
}

// SetClientEnable toggles one credential row and re-applies the core.
func (s *SingboxService) SetClientEnable(id int, enable bool) error {
	if err := database.GetDB().Model(&model.SingboxClient{}).Where("id = ?", id).Update("enable", enable).Error; err != nil {
		return err
	}
	return s.Apply()
}

// DeleteClient removes one credential row and re-applies the core.
func (s *SingboxService) DeleteClient(id int) error {
	if err := database.GetDB().Delete(&model.SingboxClient{}, id).Error; err != nil {
		return err
	}
	return s.Apply()
}

// ClientInboundTags lists the sing-box inbounds a client name is attached to.
func (s *SingboxService) ClientInboundTags(name string) []model.SingboxInboundTag {
	var tags []model.SingboxInboundTag
	_ = database.GetDB().Table("singbox_clients").
		Joins("JOIN singbox_inbounds ON singbox_inbounds.id = singbox_clients.inbound_id").
		Where("singbox_clients.name = ?", name).
		Select("singbox_inbounds.tag AS tag, singbox_inbounds.protocol AS protocol").
		Scan(&tags).Error
	return tags
}

// ClientLinks renders share links for every enabled client of an inbound.
func (s *SingboxService) ClientLinks(id int, host string) ([]singbox.ClientLink, error) {
	inbound, err := s.GetInbound(id)
	if err != nil {
		return nil, err
	}
	clients, err := s.ListClients(id)
	if err != nil {
		return nil, err
	}
	var tlsClient map[string]any
	if inbound.FrontDomain != "" {
		host = inbound.FrontDomain
	}
	if inbound.TlsId != nil {
		var row model.SingboxTLS
		if err := database.GetDB().First(&row, *inbound.TlsId).Error; err == nil {
			_ = json.Unmarshal([]byte(row.Client), &tlsClient)
		}
	}
	return singbox.BuildLinks(inbound, clients, host, tlsClient), nil
}

// InboundsWithTraffic annotates each inbound with its recorded client counters.
func (s *SingboxService) InboundsWithTraffic(_ context.Context) ([]SingboxInboundView, error) {
	inbounds, err := s.ListInbounds()
	if err != nil {
		return nil, err
	}
	counts := map[int]int{}
	totals := map[int][2]int64{}
	var rows []model.SingboxClient
	if err := database.GetDB().Find(&rows).Error; err == nil {
		for _, row := range rows {
			counts[row.InboundId]++
			total := totals[row.InboundId]
			total[0] += row.Up
			total[1] += row.Down
			totals[row.InboundId] = total
		}
	}
	views := make([]SingboxInboundView, 0, len(inbounds))
	for _, inbound := range inbounds {
		view := SingboxInboundView{SingboxInbound: inbound, ClientCount: counts[inbound.Id]}
		if total, ok := totals[inbound.Id]; ok {
			view.Up, view.Down = total[0], total[1]
		}
		views = append(views, view)
	}
	return views, nil
}

// Traffic reads the live counters of the clash_api the generated config exposes.
func (s *SingboxService) Traffic(ctx context.Context) ([]singbox.Traffic, error) {
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return singbox.ClashTraffic(queryCtx, singboxStatsAddress())
}

// StartOnBoot re-applies the stored config so the sidecar comes back with
// the panel; an absent binary is not an error.
func (s *SingboxService) StartOnBoot() error {
	if _, err := os.Stat(singbox.BinPath()); err != nil {
		return nil
	}
	inbounds, err := s.ListInbounds()
	if err != nil {
		return err
	}
	if len(inbounds) == 0 {
		return nil
	}
	return s.Apply()
}

// EnsureRunning restarts a sidecar that died, using the config on disk.
func (s *SingboxService) EnsureRunning() error {
	if _, err := os.Stat(singbox.BinPath()); err != nil {
		return nil
	}
	inbounds, err := s.ListInbounds()
	if err != nil || len(inbounds) == 0 {
		return err
	}
	return singbox.GetManager().EnsureRunning()
}

// Apply renders the config and restarts the sidecar only when it changed.
func (s *SingboxService) Apply() error {
	inbounds, err := s.ListInbounds()
	if err != nil {
		return err
	}
	(&OpsService{}).AutoSnapshot()
	clientsByInbound, err := s.clientsByInbound()
	if err != nil {
		return err
	}
	data, err := singbox.BuildConfig(pointerInbounds(inbounds), clientsByInbound, s.options())
	if err != nil {
		return err
	}
	if err := singbox.WriteConfig(data); err != nil {
		return err
	}
	if !singboxInstalled() {
		// No binary yet: keep the rendered config and start it after install.
		return nil
	}
	return singboxApply(data)
}

// Preview renders the config without touching the core.
func (s *SingboxService) Preview() (string, error) {
	inbounds, err := s.ListInbounds()
	if err != nil {
		return "", err
	}
	clientsByInbound, err := s.clientsByInbound()
	if err != nil {
		return "", err
	}
	data, err := singbox.BuildConfig(pointerInbounds(inbounds), clientsByInbound, s.options())
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// RealityKeypair generates a fresh X25519 pair for a REALITY inbound.
func (s *SingboxService) RealityKeypair() (map[string]string, error) {
	private := make([]byte, 32)
	if _, err := rand.Read(private); err != nil {
		return nil, err
	}
	public, err := curve25519.X25519(private, curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"privateKey": base64.RawURLEncoding.EncodeToString(private),
		"publicKey":  base64.RawURLEncoding.EncodeToString(public),
	}, nil
}

// Status reports the sidecar facts.
func (s *SingboxService) Status() SingboxStatusView {
	status := singbox.GetManager().Status()
	view := SingboxStatusView{
		Installed:  status.Installed,
		Configured: status.Configured,
		Running:    status.Running,
		Pid:        status.Pid,
		ConfigPath: status.ConfigPath,
		LogPath:    status.LogPath,
		StatsAddr:  singboxStatsAddress(),
		StartedAt:  status.StartedAt,
		LastError:  status.LastError,
	}
	if version, err := singbox.Version(); err == nil && version != "" && !strings.Contains(strings.ToLower(version), "unknown") {
		view.Version = version
	} else if recorded := singbox.ReadVersionFile(); recorded != "" {
		view.Version = recorded
	}
	options := s.options()
	view.PanelCertFile = options.CertFile
	view.PanelKeyFile = options.KeyFile
	return view
}

// Logs returns the tail of the sidecar log.
func (s *SingboxService) Logs(lines int) ([]string, error) {
	return singbox.GetManager().Logs(lines)
}

// Install downloads a sing-box release and re-applies the config.
func (s *SingboxService) Install(version string, force bool) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	installed, err := singbox.Install(ctx, version, force)
	if err != nil {
		return "", err
	}
	if err := s.Apply(); err != nil {
		return installed, fmt.Errorf("installed %s but config apply failed: %w", installed, err)
	}
	return installed, nil
}

func pointerInbounds(rows []model.SingboxInbound) []*model.SingboxInbound {
	out := make([]*model.SingboxInbound, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}

func (s *SingboxService) clientsByInbound() (map[int][]model.SingboxClient, error) {
	var rows []model.SingboxClient
	if err := database.GetDB().Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := map[int][]model.SingboxClient{}
	for _, row := range rows {
		out[row.InboundId] = append(out[row.InboundId], row)
	}
	return out, nil
}

func (s *SingboxService) options() singbox.Options {
	// Inbounds without their own certificate fall back to the panel's pair, and
	// that pair is the first certificate this host already manages.
	certFile, keyFile := "", ""
	if pair, ok := PreferredCertificate(); ok {
		certFile, keyFile = pair.CertFile, pair.KeyFile
	}
	templates := map[int]map[string]any{}
	var rows []model.SingboxTLS
	if err := database.GetDB().Find(&rows).Error; err == nil {
		for _, row := range rows {
			var server map[string]any
			if json.Unmarshal([]byte(row.Server), &server) == nil {
				templates[row.Id] = server
			}
		}
	}
	xrayConfig := ""
	var xraySetting model.Setting
	if err := database.GetDB().Where("key = ?", "xrayTemplateConfig").First(&xraySetting).Error; err == nil {
		xrayConfig = xraySetting.Value
	}
	return singbox.Options{
		LogLevel:   "warn",
		ClashPort:  9090,
		CertFile:   certFile,
		KeyFile:    keyFile,
		TLS:        templates,
		XrayConfig: xrayConfig,
	}
}

// ListTLS returns the reusable TLS templates.
func (s *SingboxService) ListTLS() ([]model.SingboxTLS, error) {
	var rows []model.SingboxTLS
	err := database.GetDB().Order("name").Find(&rows).Error
	return rows, err
}

// SaveTLS creates or updates a TLS template.
func (s *SingboxService) SaveTLS(in *model.SingboxTLS) (*model.SingboxTLS, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("tls template name is required")
	}
	var server map[string]any
	if err := json.Unmarshal([]byte(in.Server), &server); err != nil {
		return nil, fmt.Errorf("tls server must be a JSON object")
	}
	if err := database.GetDB().Save(in).Error; err != nil {
		return nil, err
	}
	if err := s.Apply(); err != nil {
		return nil, err
	}
	return in, nil
}

// DeleteTLS removes a template that no inbound references.
func (s *SingboxService) DeleteTLS(id int) error {
	var count int64
	if err := database.GetDB().Model(&model.SingboxInbound{}).Where("tls_id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("tls template is in use")
	}
	if err := database.GetDB().Delete(&model.SingboxTLS{}, id).Error; err != nil {
		return err
	}
	return s.Apply()
}

func (s *SingboxService) ensureTagFree(tag string, excludeID int) error {
	var count int64
	if err := database.GetDB().Model(&model.SingboxInbound{}).Where("tag = ? AND id <> ?", tag, excludeID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("tag %q is already used by another sing-box inbound", tag)
	}
	return nil
}

func (s *SingboxService) ensurePortFree(in *model.SingboxInbound, excludeID int) error {
	if in.Port <= 0 || in.Protocol == "tun" || in.Protocol == "cloudflared" || in.Protocol == "direct" {
		return nil
	}
	var count int64
	if err := database.GetDB().Model(&model.SingboxInbound{}).
		Where("port = ? AND id <> ?", in.Port, excludeID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("port %d is already used by another sing-box inbound", in.Port)
	}
	var xrayCount int64
	if err := database.GetDB().Model(&model.Inbound{}).
		Where("port = ? AND enable = ?", in.Port, true).Count(&xrayCount).Error; err != nil {
		return err
	}
	if xrayCount > 0 {
		return fmt.Errorf("port %d is already used by an xray inbound", in.Port)
	}
	return nil
}

func (s *SingboxService) ensureClientNameFree(inboundID int, name string, excludeID int) error {
	var count int64
	if err := database.GetDB().Model(&model.SingboxClient{}).
		Where("inbound_id = ? AND name = ? AND id <> ?", inboundID, name, excludeID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("client %q already exists in this inbound", name)
	}
	return nil
}

func validateClientForProtocol(inbound *model.SingboxInbound, client *model.SingboxClient) error {
	if client == nil || strings.TrimSpace(client.Name) == "" {
		return common.NewError("client name is required")
	}
	protocol := inbound.Protocol
	switch protocol {
	case "vless", "vmess", "tuic":
		if strings.TrimSpace(client.UUID) == "" {
			return fmt.Errorf("%s clients need a uuid", protocol)
		}
	case "trojan", "hysteria2", "anytls":
		if strings.TrimSpace(client.Password) == "" {
			return fmt.Errorf("%s clients need a password", protocol)
		}
	case "naive":
		if strings.TrimSpace(client.Password) == "" {
			return fmt.Errorf("naive clients need a password")
		}
	case "snell":
		if strings.TrimSpace(client.UUID) == "" && strings.TrimSpace(client.Password) == "" {
			return fmt.Errorf("snell clients need a user key")
		}
	}
	if flow := strings.TrimSpace(client.Flow); flow != "" {
		if protocol != "vless" {
			return fmt.Errorf("flow is only supported for vless clients")
		}
		if flow != "xtls-rprx-vision" {
			return fmt.Errorf("unsupported vless flow %q", flow)
		}
		if inbound.Security != "tls" && inbound.Security != "reality" && inbound.TlsId == nil {
			return fmt.Errorf("vless flow requires TLS or Reality")
		}
	}
	return nil
}
