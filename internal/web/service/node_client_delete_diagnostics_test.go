package service

import (
	"context"
	"errors"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestNodePendingDeletesDiagnostics(t *testing.T) {
	setupConflictDB(t)
	db := database.GetDB()
	node := &model.Node{Name: "diag", Scheme: "https", Address: "127.0.0.1", Port: 2053, ApiToken: "x", Enable: true}
	if err := db.Create(node).Error; err != nil {
		t.Fatal(err)
	}
	rows := []model.NodePendingClientDelete{
		{NodeId: node.Id, Email: "a@example.test", RecoveryState: "identity_mismatch", QueuedAt: 1700000000000, LastAttemptAt: 1700000060000000000},
		{NodeId: node.Id, Email: "b@example.test", RecoveryState: "", QueuedAt: 1700000001000},
		{NodeId: node.Id, Email: "c@example.test", RecoveryState: "original_identity_unavailable"},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}

	svc := &NodeService{}
	page, err := svc.GetNodePendingDeletes(context.Background(), node.Id, NodePendingDeletesParams{Limit: 2, IncludeSummary: true})
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(page.Items) != 2 || !page.HasMore || page.NextCursor != "b@example.test" {
		t.Fatalf("first page = %+v", page)
	}
	if got := page.Items[0]; got.Email != "a@example.test" || got.Reason != NodePendingDeleteReasonReceiverIdentityMismatch ||
		got.QueuedAt == nil || *got.QueuedAt != 1700000000000 || got.LastAttemptAt == nil || *got.LastAttemptAt != 1700000060000 {
		t.Fatalf("first item = %+v", got)
	}
	if page.Summary == nil || page.Summary.TotalPending != 3 || page.Summary.Quarantined != 2 ||
		page.Summary.CountsByReason.Ordinary != 1 || page.Summary.CountsByReason.ReceiverIdentityMismatch != 1 ||
		page.Summary.CountsByReason.OriginalIdentityUnavailable != 1 {
		t.Fatalf("summary = %+v", page.Summary)
	}
	if page.Summary.OldestQueuedAt == nil || *page.Summary.OldestQueuedAt != 1700000000000 {
		t.Fatalf("oldestQueuedAt = %v", page.Summary.OldestQueuedAt)
	}

	second, err := svc.GetNodePendingDeletes(context.Background(), node.Id, NodePendingDeletesParams{AfterEmail: page.NextCursor})
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(second.Items) != 1 || second.HasMore || second.Summary != nil {
		t.Fatalf("second page = %+v", second)
	}
	if second.Items[0].Reason != NodePendingDeleteReasonOriginalIdentityUnavailable {
		t.Fatalf("second item reason = %q", second.Items[0].Reason)
	}
}

func TestNodePendingDeletesRejectsBadQueries(t *testing.T) {
	setupConflictDB(t)
	svc := &NodeService{}
	if _, err := svc.GetNodePendingDeletes(context.Background(), 0, NodePendingDeletesParams{}); !errors.Is(err, ErrInvalidNodeID) {
		t.Fatalf("invalid node id: %v", err)
	}
	if _, err := svc.GetNodePendingDeletes(context.Background(), 1, NodePendingDeletesParams{Limit: 101}); !errors.Is(err, ErrInvalidPendingDeletesQuery) {
		t.Fatalf("limit over max: %v", err)
	}
	if _, err := svc.GetNodePendingDeletes(context.Background(), 999, NodePendingDeletesParams{}); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("missing node: %v", err)
	}
}
