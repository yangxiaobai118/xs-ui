package service

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

// RetireManagedReplica removes an unattached receiver client only when master
// ownership, frozen identity, and zero memberships hold.
func (s *ClientService) RetireManagedReplica(ctx context.Context, req runtime.RetireReplicaRequest) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	email := strings.TrimSpace(req.Email)
	if email == "" {
		return false, runtime.ReplicaConflictOriginalUnknown
	}
	if req.Identity == "" {
		return false, runtime.ReplicaConflictOriginalUnknown
	}
	masterGuid := strings.TrimSpace(req.MasterGuid)
	if masterGuid == "" {
		return false, runtime.ReplicaConflictMasterRequired
	}
	existing, err := s.GetRecordByEmail(nil, email)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if existing.ReplicaOwnerGuid == "" {
		return false, runtime.ReplicaConflictNotOwned
	}
	if existing.ReplicaOwnerGuid != masterGuid {
		return false, runtime.ReplicaConflictOwnerMismatch
	}
	if existing.ClientDeleteIdentity() != req.Identity {
		return false, runtime.ReplicaConflictIdentityMismatch
	}
	if err := checkReplicaNoMembership(existing); err != nil {
		return false, err
	}
	legacy, err := s.findInboundIdsByClientEmail(existing.Email)
	if err != nil {
		return false, err
	}
	if len(legacy) != 0 {
		return false, runtime.ReplicaConflictHasMemberships
	}
	err = runSerializedTxAdmitted(ctx, false, func(tx *gorm.DB) error {
		var current model.ClientRecord
		if err := tx.Where("id = ?", existing.Id).Take(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if current.Email != email || current.ReplicaOwnerGuid != masterGuid || current.ClientDeleteIdentity() != req.Identity {
			return runtime.ReplicaConflictIdentityMismatch
		}
		if err := checkReplicaNoMembership(&current); err != nil {
			return err
		}
		if err := adjustGroupBaselinesForRemovedTraffic(tx, []string{current.Email}); err != nil {
			return err
		}
		if err := tx.Where("client_id = ?", current.Id).Delete(&model.ClientExternalLink{}).Error; err != nil {
			return err
		}
		res := tx.Where("id = ? AND email = ? AND replica_owner_guid = ?", current.Id, current.Email, masterGuid).
			Delete(&model.ClientRecord{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return runtime.ReplicaConflictHasMemberships
		}
		if subID := strings.TrimSpace(current.SubID); subID != "" {
			if err := deleteUnownedOrphanHWIDs(tx, []string{subID}); err != nil {
				return err
			}
		}
		return deleteFinalOrphanTraffic(tx, []string{current.Email})
	}, nil)
	if err != nil {
		return false, err
	}
	InvalidateSubData()
	return false, nil
}

func checkReplicaNoMembership(record *model.ClientRecord) error {
	var attached bool
	if err := database.GetDB().Raw("SELECT EXISTS(SELECT 1 FROM client_inbounds WHERE client_id = ?)", record.Id).Scan(&attached).Error; err != nil {
		return err
	}
	if attached {
		return runtime.ReplicaConflictHasMemberships
	}
	return nil
}

// VerifyNodeReplicaRetirement confirms that no desired record, pending cleanup,
// legacy membership or running Xray credential still names the retired email.
func (s *XrayService) VerifyNodeReplicaRetirement(ctx context.Context, email string) (bool, error) {
	if ctx != nil && ctx.Err() != nil {
		return false, ctx.Err()
	}
	db := database.GetDB()
	if ctx != nil {
		db = db.WithContext(ctx)
	}
	var blocked bool
	err := readNodeSnapshot(db, func(tx *gorm.DB) error {
		if err := tx.Raw(`
			SELECT EXISTS(SELECT 1 FROM clients WHERE email = ?) OR
			       EXISTS(SELECT 1 FROM node_pending_client_deletes WHERE email = ?) OR
			       EXISTS(SELECT 1 FROM node_pending_replica_retirements WHERE email = ?)`,
			email, email, email).Scan(&blocked).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if blocked {
		return false, nil
	}
	legacy, err := (&ClientService{}).findInboundIdsByClientEmail(email)
	if err != nil {
		return false, err
	}
	if len(legacy) != 0 {
		return false, runtime.ReplicaConflictHasMemberships
	}
	process := currentXrayProcess()
	if process != nil {
		if cfg := process.GetConfig(); cfg != nil {
			if _, ok := xray.ClientEmails(cfg)[email]; ok {
				return false, nil
			}
		}
	}
	return true, nil
}
