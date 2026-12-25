package service

import (
	"maps"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

// deleteFinalOrphanTraffic is only for final deletion; callers establish eligibility first.
func deleteFinalOrphanTraffic(tx *gorm.DB, emails []string) error {
	for _, batch := range chunkStrings(emails, sqlInChunk) {
		for _, row := range []any{&xray.ClientTraffic{}, &model.NodeClientTraffic{}, &model.NodeClientIp{}} {
			if err := tx.Where("email IN ?", batch).Delete(row).Error; err != nil {
				return err
			}
		}
	}
	if err := (&InboundService{}).delClientIPsByEmails(tx, emails); err != nil {
		return err
	}
	return clearGlobalTraffic(tx, emails...)
}

// deleteUnownedOrphanHWIDs clears device registrations only after the last owner is gone.
func deleteUnownedOrphanHWIDs(tx *gorm.DB, subIDs []string) error {
	if len(subIDs) == 0 {
		return nil
	}
	unowned := make(map[string]struct{}, len(subIDs))
	for _, subID := range subIDs {
		unowned[subID] = struct{}{}
	}
	// Legacy imports can carry whitespace around a SubID; normalize like the HWID service.
	rows, err := tx.Model(&model.ClientRecord{}).Select("sub_id").Where("sub_id <> ''").Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for len(unowned) != 0 && rows.Next() {
		var subID string
		if err := rows.Scan(&subID); err != nil {
			return err
		}
		delete(unowned, strings.TrimSpace(subID))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	return clearClientHwidsBySubIDTx(tx, slices.Sorted(maps.Keys(unowned))...)
}
