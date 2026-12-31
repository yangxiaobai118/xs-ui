package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/logger"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
)

const nodeClientDeletePage = 200

var legacyClientDeleteWarned sync.Map

var ErrNodeClientDeletePending = errors.New("node client deletes are still pending")

// queueNodeClientDeletes records a permanent client delete before any runtime
// push so an offline node cannot resurrect the client on a later reconcile.
func queueNodeClientDeletes(tx *gorm.DB, nodeID *int, emails []string) ([]model.NodePendingClientDelete, error) {
	if nodeID == nil || len(emails) == 0 {
		return nil, nil
	}
	clients := make(map[string]model.ClientRecord, len(emails))
	for _, batch := range chunkStrings(emails, sqlInChunk) {
		var records []model.ClientRecord
		if err := tx.Select("id", "email", "created_at", "sub_id").Where("email IN ?", batch).Find(&records).Error; err != nil {
			return nil, err
		}
		for _, record := range records {
			clients[record.Email] = record
		}
	}
	generation := uuid.NewString()
	queuedAt := time.Now().UnixMilli()
	rows := make([]model.NodePendingClientDelete, 0, len(emails))
	for _, email := range emails {
		client := clients[email]
		rows = append(rows, model.NodePendingClientDelete{
			NodeId: *nodeID, Email: email, ClientId: client.Id, Generation: generation,
			Identity: client.ClientDeleteIdentity(), QueuedAt: queuedAt,
		})
	}
	err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "node_id"}, {Name: "email"}},
		DoUpdates: clause.AssignmentColumns([]string{"client_id", "generation", "last_attempt_at", "queued_at", "identity", "remote_record", "remote_version", "recovery_state"}),
	}).CreateInBatches(rows, 200).Error
	if err != nil {
		return nil, err
	}
	if err := database.ClearNodeClientReplicasForFullDeleteTx(tx, *nodeID, emails); err != nil {
		return nil, err
	}
	return rows, nil
}

func nodeClientDeleteDesired(db *gorm.DB, nodeID int, email string) (bool, error) {
	var desired bool
	err := db.Raw(`SELECT EXISTS(SELECT 1 FROM client_inbounds
		JOIN clients ON clients.id = client_inbounds.client_id
		JOIN inbounds ON inbounds.id = client_inbounds.inbound_id
		WHERE inbounds.node_id = ? AND clients.email = ?)`, nodeID, email).Scan(&desired).Error
	return desired, err
}

type boundClientDeleteRuntime interface {
	SupportsBoundClientDelete() bool
	BindClientDelete(context.Context, string, string) (int, string, bool, error)
	DeleteBoundClient(context.Context, string, string, int) error
}

func deleteNodeClientBound(ctx context.Context, nodeID int, rt runtime.Runtime, email, identity string) error {
	if rt == nil {
		return errors.New("node runtime is unavailable")
	}
	if identity != "" {
		if bound, ok := rt.(boundClientDeleteRuntime); ok && bound.SupportsBoundClientDelete() {
			recordID, version, supported, err := bound.BindClientDelete(ctx, email, identity)
			if err != nil {
				return err
			}
			if supported {
				legacyClientDeleteWarned.Delete(nodeID)
				return bound.DeleteBoundClient(ctx, email, version, recordID)
			}
		}
	}
	if _, loaded := legacyClientDeleteWarned.LoadOrStore(nodeID, struct{}{}); !loaded {
		logger.Warningf("node %d: client delete falls back to the legacy protocol; node does not advertise %s (first affected client: %q)", nodeID, wirecodec.CapBoundClientDelete, email)
	}
	return rt.DeleteClient(ctx, email)
}

// nodeClientDeleteQuarantineState names a deletion only an operator or a node upgrade can settle.
// Retrying it changes nothing, so it must not hold the node's config sync.
func nodeClientDeleteQuarantineState(err error) string {
	switch {
	case errors.Is(err, runtime.ErrNodeDeleteBindingMismatch):
		return "identity_mismatch"
	case errors.Is(err, runtime.ErrNodeDeleteOriginalUnknown):
		return "original_identity_unavailable"
	}
	return ""
}

func applyNodeClientDelete(ctx context.Context, rt runtime.Runtime, row model.NodePendingClientDelete) error {
	db := database.GetDB().WithContext(ctx)
	var current model.NodePendingClientDelete
	res := db.Where("node_id = ? AND email = ? AND generation = ?", row.NodeId, row.Email, row.Generation).Limit(1).Find(&current)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return nil
	}
	desired, err := nodeClientDeleteDesired(db, row.NodeId, row.Email)
	if err != nil {
		return err
	}
	if !desired {
		if delErr := deleteNodeClientBound(ctx, row.NodeId, rt, row.Email, row.Identity); delErr != nil {
			same := db.Model(&model.NodePendingClientDelete{}).
				Where("node_id = ? AND email = ? AND generation = ?", row.NodeId, row.Email, row.Generation)
			if state := nodeClientDeleteQuarantineState(delErr); state != "" {
				return same.Updates(map[string]any{"last_attempt_at": time.Now().UnixNano(), "recovery_state": state}).Error
			}
			_ = same.Update("last_attempt_at", time.Now().UnixNano()).Error
			return delErr
		}
	}
	return db.Where("node_id = ? AND email = ? AND generation = ?", row.NodeId, row.Email, row.Generation).
		Delete(&model.NodePendingClientDelete{}).Error
}

// deliverNodeClientDeletes sends one bounded page under the node turn. One
// deletion that cannot settle is set aside instead of holding the rest back.
func deliverNodeClientDeletes(ctx context.Context, nodeID int, rt runtime.Runtime, _ nodeMoveFences) error {
	if rt == nil {
		return errors.New("node runtime is unavailable")
	}
	db := database.GetDB().WithContext(ctx)
	// A client that came back no longer needs its quarantined deletion; a later delete queues a new row.
	if err := db.Exec(`DELETE FROM node_pending_client_deletes
		WHERE node_id = ? AND recovery_state <> '' AND EXISTS (
			SELECT 1 FROM client_inbounds
			JOIN clients ON clients.id = client_inbounds.client_id
			JOIN inbounds ON inbounds.id = client_inbounds.inbound_id
			WHERE inbounds.node_id = ? AND clients.email = node_pending_client_deletes.email
		)`, nodeID, nodeID).Error; err != nil {
		return err
	}
	var rows []model.NodePendingClientDelete
	if err := db.Where("node_id = ? AND recovery_state = ?", nodeID, "").
		Order("last_attempt_at, email").
		Limit(nodeClientDeletePage).Find(&rows).Error; err != nil {
		return err
	}
	var firstErr error
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := applyNodeClientDelete(ctx, rt, row); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if ctx.Err() != nil {
				break
			}
		}
	}
	var remaining int64
	if err := db.Model(&model.NodePendingClientDelete{}).Where("node_id = ? AND recovery_state = ?", nodeID, "").Count(&remaining).Error; err != nil {
		return err
	}
	if remaining > 0 {
		if firstErr != nil {
			return errors.Join(ErrNodeClientDeletePending, firstErr)
		}
		return ErrNodeClientDeletePending
	}
	return nil
}
