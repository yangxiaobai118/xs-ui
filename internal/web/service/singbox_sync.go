package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func randomClientPassword() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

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

// DeleteClientsByName removes every sing-box credential with this client name.
func (s *SingboxService) DeleteClientsByName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	return database.GetDB().Where("name = ?", name).Delete(&model.SingboxClient{}).Error
}

// SyncClientInbounds makes the client name exist in exactly the given inbounds.
func (s *SingboxService) SyncClientInbounds(name string, inboundIDs []int, previousName string) error {
	name = strings.TrimSpace(name)
	previousName = strings.TrimSpace(previousName)
	if name == "" {
		return fmt.Errorf("client name is required")
	}
	db := database.GetDB()
	if previousName != "" && previousName != name {
		if err := db.Model(&model.SingboxClient{}).
			Where("name = ?", previousName).
			Update("name", name).Error; err != nil {
			return err
		}
	}
	wanted := make(map[int]bool, len(inboundIDs))
	for _, id := range inboundIDs {
		wanted[id] = true
	}
	var existing []model.SingboxClient
	if err := db.Where("name = ?", name).Find(&existing).Error; err != nil {
		return err
	}
	for index := range existing {
		if !wanted[existing[index].InboundId] {
			if err := db.Delete(&existing[index]).Error; err != nil {
				return err
			}
		}
	}
	for _, id := range inboundIDs {
		var count int64
		if err := db.Model(&model.SingboxClient{}).
			Where("name = ? AND inbound_id = ?", name, id).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		inbound, err := s.GetInbound(id)
		if err != nil {
			return err
		}
		client := &model.SingboxClient{
			InboundId: id,
			Name:      name,
			UUID:      uuid.NewString(),
			Password:  randomClientPassword(),
			Enable:    true,
		}
		if err := validateClientForProtocol(inbound, client); err != nil {
			return err
		}
		if err := db.Create(client).Error; err != nil {
			return err
		}
	}
	return nil
}
