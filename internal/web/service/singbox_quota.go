package service

import (
	"strings"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/logger"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

// reconcileClientQuotas mirrors the shared client record's lifecycle onto the
// sing-box credential rows. Sing-box usage is already folded into
// client_traffics, so totalGB and expiryTime mean the same thing for Xray and
// sing-box nodes. Apply is called once when any credential changes.
func (s *SingboxService) reconcileClientQuotas() {
	db := database.GetDB()
	var names []string
	if err := db.Model(&model.SingboxClient{}).Distinct().Pluck("name", &names).Error; err != nil {
		logger.Warning("list sing-box quota clients:", err)
		return
	}
	now := time.Now().UnixMilli()
	changed := false
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		var rec model.ClientRecord
		if err := db.Where("email = ?", name).First(&rec).Error; err != nil {
			continue
		}
		var ct xray.ClientTraffic
		hasTraffic := db.Where("email = ?", name).First(&ct).Error == nil
		used := int64(0)
		if hasTraffic {
			used = ct.Up + ct.Down
		}
		depleted := (rec.TotalGB > 0 && used >= rec.TotalGB) ||
			(rec.ExpiryTime > 0 && rec.ExpiryTime <= now)
		if rec.Enable && depleted {
			if err := db.Model(&model.ClientRecord{}).Where("id = ?", rec.Id).
				Updates(map[string]any{"enable": false, "updated_at": now}).Error; err != nil {
				logger.Warning("disable over-quota client record:", err)
				continue
			}
			rec.Enable = false
		}
		// Keep the shared counter's own cap in step with the client record;
		// the Xray quota loop reads client_traffics.total, not clients.total_gb.
		if hasTraffic && (ct.Total != rec.TotalGB || ct.ExpiryTime != rec.ExpiryTime) {
			if err := db.Model(&xray.ClientTraffic{}).Where("id = ?", ct.Id).
				Updates(map[string]any{"total": rec.TotalGB, "expiry_time": rec.ExpiryTime}).Error; err != nil {
				logger.Warning("sync shared traffic quota:", err)
			}
		}
		desired := rec.Enable && !depleted
		var rows []model.SingboxClient
		if err := db.Where("name = ?", name).Find(&rows).Error; err != nil {
			logger.Warning("list sing-box quota rows:", err)
			continue
		}
		for i := range rows {
			row := &rows[i]
			if row.Enable == desired && row.ExpiryTime == rec.ExpiryTime {
				continue
			}
			if err := db.Model(&model.SingboxClient{}).Where("id = ?", row.Id).
				Updates(map[string]any{"enable": desired, "expiry_time": rec.ExpiryTime}).Error; err != nil {
				logger.Warning("sync sing-box quota row:", err)
				continue
			}
			changed = true
		}
	}
	if changed {
		if err := s.Apply(); err != nil {
			logger.Warning("apply sing-box quota changes:", err)
		}
	}
}
