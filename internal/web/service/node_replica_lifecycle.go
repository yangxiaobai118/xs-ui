package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
)

// promoteClientReplicaRetirementsTx queues conditional cleanups for frozen
// former-peer associations before a permanent client delete removes them.
func promoteClientReplicaRetirementsTx(tx *gorm.DB, clientIDs []int) ([]int, error) {
	if len(clientIDs) == 0 {
		return nil, nil
	}
	var replicas []model.NodeClientReplica
	for _, batch := range chunkInts(uniqueInts(clientIDs), sqlInChunk) {
		var rows []model.NodeClientReplica
		if err := tx.Where("client_id IN ?", batch).Find(&rows).Error; err != nil {
			return nil, err
		}
		replicas = append(replicas, rows...)
	}
	if len(replicas) == 0 {
		return nil, nil
	}
	var masterGuid string
	if err := tx.Model(&model.Setting{}).Select("value").Where("key = ?", "panelGuid").Scan(&masterGuid).Error; err != nil {
		return nil, err
	}
	masterGuid = trimSpace(masterGuid)
	now := time.Now().UnixMilli()
	generation := uuid.NewString()
	rows := make([]model.NodePendingReplicaRetirement, 0, len(replicas))
	promoted := make([]int, 0)
	seen := make(map[int]struct{})
	for _, rep := range replicas {
		if rep.NodeId <= 0 || rep.Email == "" || rep.Identity == "" || masterGuid == "" {
			continue
		}
		var covered int64
		if err := tx.Model(&model.NodePendingClientDelete{}).
			Where("node_id = ? AND email = ?", rep.NodeId, rep.Email).Count(&covered).Error; err != nil {
			return nil, err
		}
		if covered > 0 {
			continue
		}
		rows = append(rows, model.NodePendingReplicaRetirement{
			NodeId: rep.NodeId, Email: rep.Email, ClientId: rep.ClientId, Generation: generation,
			Identity: rep.Identity, MasterGuid: masterGuid, NodeGuid: rep.NodeGuid,
			NodeCreatedAt: rep.NodeCreatedAt, QueuedAt: now,
		})
		if _, ok := seen[rep.NodeId]; !ok {
			seen[rep.NodeId] = struct{}{}
			promoted = append(promoted, rep.NodeId)
		}
	}
	if len(rows) > 0 {
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "node_id"}, {Name: "email"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"client_id", "generation", "identity", "master_guid", "node_guid",
				"node_created_at", "last_attempt_at", "queued_at", "recovery_state",
			}),
		}).CreateInBatches(rows, 200).Error; err != nil {
			return nil, err
		}
	}
	for _, batch := range chunkInts(uniqueInts(clientIDs), sqlInChunk) {
		if err := tx.Where("client_id IN ?", batch).Delete(&model.NodeClientReplica{}).Error; err != nil {
			return nil, err
		}
	}
	return promoted, nil
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func replicaRetirementDesired(db *gorm.DB, row model.NodePendingReplicaRetirement) (bool, error) {
	var desired bool
	err := db.Raw(`SELECT EXISTS(SELECT 1 FROM client_inbounds
		JOIN inbounds ON inbounds.id = client_inbounds.inbound_id
		WHERE client_inbounds.client_id = ? AND inbounds.node_id = ?)`, row.ClientId, row.NodeId).Scan(&desired).Error
	return desired, err
}

// deliverNodeReplicaRetirements processes a bounded page after a clean node
// reconcile. Conflicts quarantine the row; transient failures keep it for retry.
func deliverNodeReplicaRetirements(ctx context.Context, rt *runtime.Remote, n *model.Node) error {
	if rt == nil || n == nil || n.Id <= 0 {
		return nil
	}
	db := database.GetDB().WithContext(ctx)
	var rows []model.NodePendingReplicaRetirement
	if err := db.Where("node_id = ?", n.Id).Order("last_attempt_at, email").Limit(100).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		desired, err := replicaRetirementDesired(db, row)
		if err != nil {
			return err
		}
		if desired {
			if err := deleteNodeReplicaRetirement(db, row); err != nil {
				return err
			}
			continue
		}
		supported, err := rt.SupportsConditionalReplicaRetire(ctx)
		if err != nil {
			return err
		}
		if !supported {
			if err := quarantineNodeReplicaRetirement(db, row, "unsupported_peer"); err != nil {
				return err
			}
			continue
		}
		_, err = rt.RetireManagedReplica(ctx, runtime.RetireReplicaRequest{
			Email: row.Email, Identity: row.Identity, MasterGuid: row.MasterGuid,
		})
		if err != nil {
			var conflict runtime.ReplicaRetireConflict
			if errors.As(err, &conflict) {
				if qerr := quarantineNodeReplicaRetirement(db, row, string(conflict)); qerr != nil {
					return qerr
				}
				continue
			}
			return err
		}
		if err := deleteNodeReplicaRetirement(db, row); err != nil {
			return err
		}
	}
	return nil
}

func deleteNodeReplicaRetirement(db *gorm.DB, row model.NodePendingReplicaRetirement) error {
	return db.Where("node_id = ? AND email = ? AND generation = ?", row.NodeId, row.Email, row.Generation).
		Delete(&model.NodePendingReplicaRetirement{}).Error
}

func quarantineNodeReplicaRetirement(db *gorm.DB, row model.NodePendingReplicaRetirement, state string) error {
	return db.Model(&model.NodePendingReplicaRetirement{}).
		Where("node_id = ? AND email = ? AND generation = ?", row.NodeId, row.Email, row.Generation).
		Update("recovery_state", state).Error
}
