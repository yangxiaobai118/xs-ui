package service

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/logger"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
)

const (
	depletionRetryInterval        = 5 * time.Second
	depletionDeliveryPage         = 1024
	remoteDepletionDeliveryBudget = 10 * time.Second
)

var remoteDepletionDispatch atomic.Bool

func queueRemoteDepletion(tx *gorm.DB, nodeEmails map[int][]string) error {
	if len(nodeEmails) == 0 {
		return nil
	}
	nodeIDs := make([]int, 0, len(nodeEmails))
	for id := range nodeEmails {
		nodeIDs = append(nodeIDs, id)
	}
	var nodes []model.Node
	if err := tx.Where("id IN ?", nodeIDs).Find(&nodes).Error; err != nil {
		return err
	}
	generation := uuid.NewString()
	for _, node := range nodes {
		emails := nodeEmails[node.Id]
		if len(emails) == 0 {
			continue
		}
		var clients []struct {
			Id        int
			Email     string
			CreatedAt int64
		}
		for _, batch := range chunkStrings(emails, sqlInChunk) {
			var found []struct {
				Id        int
				Email     string
				CreatedAt int64
			}
			if err := tx.Table("clients c").Select("c.id, c.email, c.created_at").
				Where("c.email IN ?", batch).Order("c.id").Scan(&found).Error; err != nil {
				return err
			}
			clients = append(clients, found...)
		}
		if len(clients) == 0 {
			continue
		}
		rows := make([]model.NodePendingDepletion, 0, len(clients))
		for _, client := range clients {
			rows = append(rows, model.NodePendingDepletion{
				NodeID: node.Id, Email: client.Email, ClientID: client.Id, ClientCreatedAt: client.CreatedAt,
				ReceiverGUID: node.Guid, Generation: generation,
			})
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "node_id"}, {Name: "email"}},
			UpdateAll: true,
		}).CreateInBatches(rows, 200).Error; err != nil {
			return err
		}
	}
	return nil
}

// DeliverRemoteDepletions sends due cutoff requests and removes acknowledged rows.
func DeliverRemoteDepletions(ctx context.Context) {
	if !remoteDepletionDispatch.CompareAndSwap(false, true) {
		return
	}
	defer remoteDepletionDispatch.Store(false)
	mgr := runtime.GetManager()
	if mgr == nil {
		return
	}
	db := database.GetDB()
	now := time.Now()
	var rows []model.NodePendingDepletion
	if err := db.Where("last_attempt_at <= ?", now.Add(-depletionRetryInterval).UnixMilli()).
		Order("node_id, email").Limit(depletionDeliveryPage).Find(&rows).Error; err != nil {
		logger.Warning("load pending node depletions failed:", err)
		return
	}
	byNode := make(map[int][]model.NodePendingDepletion)
	for _, row := range rows {
		byNode[row.NodeID] = append(byNode[row.NodeID], row)
	}
	for nodeID, pending := range byNode {
		var node model.Node
		if err := db.Where("id = ?", nodeID).Take(&node).Error; err != nil {
			continue
		}
		rt, err := mgr.RuntimeFor(&nodeID)
		if err != nil {
			_ = db.Model(&model.NodePendingDepletion{}).Where("node_id = ?", nodeID).
				Update("last_attempt_at", now.UnixMilli()).Error
			continue
		}
		emails := make([]string, 0, len(pending))
		for _, row := range pending {
			emails = append(emails, row.Email)
		}
		var stillDisabled []string
		for _, batch := range chunkStrings(emails, sqlInChunk) {
			var found []string
			if err := db.Model(&model.ClientRecord{}).Where("email IN ? AND enable = ?", batch, false).
				Pluck("email", &found).Error; err != nil {
				logger.Warning("check node depletion desired state failed:", err)
				continue
			}
			stillDisabled = append(stillDisabled, found...)
		}
		disabledSet := make(map[string]struct{}, len(stillDisabled))
		for _, email := range stillDisabled {
			disabledSet[email] = struct{}{}
		}
		emails = emails[:0]
		for _, row := range pending {
			if _, ok := disabledSet[row.Email]; ok {
				emails = append(emails, row.Email)
				continue
			}
			_ = db.Where("node_id = ? AND email = ?", nodeID, row.Email).Delete(&model.NodePendingDepletion{}).Error
		}
		if len(emails) == 0 {
			continue
		}
		opCtx, cancel := context.WithTimeout(ctx, remoteDepletionDeliveryBudget)
		if dropper, ok := rt.(interface {
			DropDepletedSessions(context.Context, string, []string) error
		}); ok {
			err = dropper.DropDepletedSessions(opCtx, node.Guid, emails)
		} else {
			err = rt.RestartXray(opCtx)
		}
		cancel()
		if err != nil {
			logger.Warning("remote depletion cutoff for node", nodeID, "failed:", err)
			_ = db.Model(&model.NodePendingDepletion{}).Where("node_id = ?", nodeID).
				Update("last_attempt_at", now.UnixMilli()).Error
			continue
		}
		if err := db.Where("node_id = ? AND email IN ?", nodeID, emails).
			Delete(&model.NodePendingDepletion{}).Error; err != nil {
			logger.Warning("clear delivered node depletions failed:", err)
		}
	}
}
