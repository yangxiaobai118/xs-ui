package service

import (
	"fmt"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// ClientInboundIDs lists the sing-box inbounds a client name is attached to.
func (s *SingboxService) ClientInboundIDs(name string) ([]int, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return []int{}, nil
	}
	var ids []int
	err := database.GetDB().Model(&model.SingboxClient{}).
		Where("name = ?", name).
		Distinct().
		Pluck("inbound_id", &ids).Error
	return ids, err
}

// DeleteClientsByName removes every synced sing-box credential with this name.
func (s *SingboxService) DeleteClientsByName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	result := database.GetDB().Where("name = ?", name).Delete(&model.SingboxClient{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return nil
	}
	return s.Apply()
}

// singboxCredentials maps the panel client onto one inbound: hysteria2 reads the
// auth secret, and a flow is only meaningful for a vless inbound with TLS/Reality.
func singboxCredentials(record model.ClientRecord, inbound *model.SingboxInbound) (uuid, password, flow string) {
	uuid = record.UUID
	password = record.Password
	if inbound.Protocol == "hysteria2" && record.Auth != "" {
		password = record.Auth
	} else if password == "" {
		password = record.Auth
	}
	if inbound.Protocol == "vless" && (inbound.Security == "tls" || inbound.Security == "reality" || inbound.TlsId != nil) {
		flow = record.Flow
	}
	return uuid, password, flow
}

// SyncClientInbounds makes the panel client exist in exactly the given inbounds,
// mirroring its credentials so the subscription and the core share one identity.
func (s *SingboxService) SyncClientInbounds(name string, inboundIDs []int, previousName string) (bool, error) {
	name = strings.TrimSpace(name)
	previousName = strings.TrimSpace(previousName)
	if name == "" {
		return false, fmt.Errorf("client name is required")
	}
	db := database.GetDB()
	var record model.ClientRecord
	if err := db.Where("email = ?", name).First(&record).Error; err != nil {
		return false, fmt.Errorf("client %q not found", name)
	}
	changed := false
	if previousName != "" && previousName != name {
		result := db.Model(&model.SingboxClient{}).Where("name = ?", previousName).Update("name", name)
		if result.Error != nil {
			return false, result.Error
		}
		changed = changed || result.RowsAffected > 0
	}
	inbounds := make(map[int]*model.SingboxInbound, len(inboundIDs))
	order := make([]int, 0, len(inboundIDs))
	for _, id := range inboundIDs {
		if _, ok := inbounds[id]; ok {
			continue
		}
		inbound, err := s.GetInbound(id)
		if err != nil {
			return false, err
		}
		inbounds[id] = inbound
		order = append(order, id)
	}
	var existing []model.SingboxClient
	if err := db.Where("name = ?", name).Find(&existing).Error; err != nil {
		return false, err
	}
	kept := make(map[int]bool, len(existing))
	for index := range existing {
		row := existing[index]
		inbound, wanted := inbounds[row.InboundId]
		if !wanted {
			if err := db.Delete(&model.SingboxClient{}, row.Id).Error; err != nil {
				return false, err
			}
			changed = true
			continue
		}
		kept[row.InboundId] = true
		uuid, password, flow := singboxCredentials(record, inbound)
		if row.UUID == uuid && row.Password == password && row.Flow == flow && row.SubId == record.SubID &&
			row.Enable == record.Enable && row.ExpiryTime == record.ExpiryTime {
			continue
		}
		if err := db.Model(&model.SingboxClient{}).Where("id = ?", row.Id).Updates(map[string]any{
			"uuid":        uuid,
			"password":    password,
			"flow":        flow,
			"sub_id":      record.SubID,
			"enable":      record.Enable,
			"expiry_time": record.ExpiryTime,
		}).Error; err != nil {
			return false, err
		}
		changed = true
	}
	for _, id := range order {
		inbound := inbounds[id]
		if kept[id] {
			continue
		}
		uuid, password, flow := singboxCredentials(record, inbound)
		client := &model.SingboxClient{
			InboundId:  id,
			Name:       name,
			UUID:       uuid,
			Password:   password,
			Flow:       flow,
			SubId:      record.SubID,
			Enable:     record.Enable,
			ExpiryTime: record.ExpiryTime,
		}
		if err := validateClientForProtocol(inbound, client); err != nil {
			return false, err
		}
		if err := db.Create(client).Error; err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}
