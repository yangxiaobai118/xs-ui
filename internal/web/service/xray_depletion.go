package service

import (
	"context"
	"errors"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

var ErrDepletionDesiredStatePending = errors.New("depletion cutoff is waiting for disabled credentials")

// DropDepletedSessionsContext replaces the local core only when the requested
// credentials are no longer active in desired state and the running core still
// serves them. It never starts a core the operator stopped.
func (s *XrayService) DropDepletedSessionsContext(ctx context.Context, emails []string) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	normalized := normalizeDepletionEmails(emails)
	if len(normalized) == 0 {
		return errors.New("depletion cutoff requires at least one email")
	}
	active, err := activeDepletionEmails(ctx, normalized)
	if err != nil {
		return err
	}
	if len(active) != 0 {
		return ErrDepletionDesiredStatePending
	}
	if !s.IsXrayRunning() {
		return nil
	}
	process := currentXrayProcess()
	if process == nil {
		return nil
	}
	cfg := process.GetConfig()
	if cfg == nil {
		return nil
	}
	served := xray.ClientEmails(cfg)
	cutOff := false
	for _, email := range normalized {
		if _, ok := served[email]; ok {
			cutOff = true
			break
		}
	}
	if !cutOff {
		return nil
	}
	return s.RestartXray(false)
}

func activeDepletionEmails(ctx context.Context, emails []string) (map[string]struct{}, error) {
	active := make(map[string]struct{}, len(emails))
	if len(emails) == 0 {
		return active, nil
	}
	db := database.GetDB()
	if ctx != nil {
		db = db.WithContext(ctx)
	}
	nonXrayProtocols := []model.Protocol{model.MTProto, model.AmneziaWG, model.TUIC, model.WireGuard}
	for _, batch := range chunkStrings(emails, sqlInChunk) {
		var rows []struct {
			Email          string         `gorm:"column:email"`
			Protocol       model.Protocol `gorm:"column:protocol"`
			StreamSettings string         `gorm:"column:stream_settings"`
		}
		if err := db.Table("clients").
			Select("clients.email, inbounds.protocol, inbounds.stream_settings").
			Joins("JOIN client_inbounds ON client_inbounds.client_id = clients.id").
			Joins("JOIN inbounds ON inbounds.id = client_inbounds.inbound_id").
			Where("clients.email IN ? AND clients.enable = ?", batch, true).
			Where("inbounds.enable = ? AND inbounds.node_id IS NULL AND inbounds.protocol NOT IN ?", true, nonXrayProtocols).
			Where("NOT EXISTS (SELECT 1 FROM client_traffics ct WHERE ct.email = clients.email AND ct.enable = ?)", false).
			Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Protocol == model.Shadowsocks && validateShadowsocksReality(&model.Inbound{
				Protocol:       row.Protocol,
				StreamSettings: row.StreamSettings,
			}) != nil {
				continue
			}
			active[row.Email] = struct{}{}
		}
	}
	return active, nil
}

func normalizeDepletionEmails(emails []string) []string {
	if len(emails) == 0 {
		return nil
	}
	out := make([]string, 0, len(emails))
	for _, email := range emails {
		if strings.TrimSpace(email) == "" {
			continue
		}
		out = append(out, email)
	}
	return out
}
