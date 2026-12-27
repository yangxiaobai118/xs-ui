package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

var ErrIneligibleNodeSnapshot = fmt.Errorf("node snapshot scope changed: %w", context.Canceled)

var ErrStaleNodeAccountingSnapshot = errors.New("node accounting authority changed during retry")

func loadNodeMergeScope(db *gorm.DB, nodeID int, sampledNode *model.Node) (model.Node, error) {
	var row model.Node
	if sampledNode == nil {
		db.Select("guid", "config_dirty", "config_dirty_at", "inbound_sync_mode", "inbound_tags").Where("id = ?", nodeID).First(&row)
		row.Id = nodeID
		return row, nil
	}
	err := db.Select("id", "created_at", "inbounds_adopted_at", "enable", "status", "guid", "uptime_secs", "scheme",
		"address", "port", "base_path", "api_token", "allow_private_address",
		"tls_verify_mode", "pinned_cert_sha256", "outbound_tag", "config_dirty", "config_dirty_at",
		"inbound_sync_mode", "inbound_tags").Where("id = ?", nodeID).First(&row).Error
	if err != nil {
		return row, err
	}
	decryptToken(&row)
	if !row.Enable || row.Status != "online" || !runtime.SameNodeSnapshotScope(sampledNode, &row) {
		return row, ErrIneligibleNodeSnapshot
	}
	return row, nil
}

func effectiveNodeKeyWithDB(db *gorm.DB, node *model.Node, masterGuid string) (string, error) {
	if node.Guid == "" || node.Guid == masterGuid {
		return synthNodeGuid(node.Id), nil
	}
	var sameGuid int64
	err := db.Model(&model.Node{}).Where("guid = ?", node.Guid).Count(&sameGuid).Error
	if sameGuid > 1 {
		return synthNodeGuid(node.Id), err
	}
	return node.Guid, err
}

func isPostgresText(s string) bool {
	return strings.IndexByte(s, 0) < 0 && utf8.ValidString(s)
}

func nodeSnapshotOriginKey(ib *model.Inbound, nodeGuid, selfKey string) string {
	if ib.OriginNodeGuid != "" && ib.OriginNodeGuid != nodeGuid && len(ib.OriginNodeGuid) <= maxPanelGuidLen {
		return ib.OriginNodeGuid
	}
	return selfKey
}

type nodeClientTrafficWrite struct {
	stats              xray.ClientTraffic
	deltaUp, deltaDown int64
}

func upsertNodeBaselines(tx *gorm.DB, changes map[string]model.NodeClientTraffic) error {
	if len(changes) == 0 {
		return nil
	}
	rows := make([]model.NodeClientTraffic, 0, len(changes))
	for _, email := range slices.Sorted(maps.Keys(changes)) {
		rows = append(rows, changes[email])
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "node_id"}, {Name: "email"}},
		DoUpdates: clause.AssignmentColumns([]string{"up", "down", "dipped_while_frozen", "reset_count"}),
	}).CreateInBatches(rows, sqliteMaxVars/6).Error
}

func reportedOwnOnlineTotal(snap *runtime.TrafficSnapshot, nodeGuid string) int {
	emails := snap.OnlineEmails
	if len(snap.OnlineTree) > 0 {
		emails = snap.OnlineTree[nodeGuid]
	}
	distinct := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		distinct[email] = struct{}{}
	}
	return len(distinct)
}

func publishNodeSnapshotOnline(ctx context.Context, poll *xray.NodeOnlinePoll, snap *runtime.TrafficSnapshot, nodeRow model.Node,
	tagToCentral map[string]*model.Inbound, observedAt time.Time, ownOnlineTotal int, missingOnlineReason string,
) {
	selfKey := effectiveNodeKey(&nodeRow)
	guidShared := nodeRow.Guid != "" && selfKey != nodeRow.Guid
	originGuidFor := func(ib *model.Inbound) string { return nodeSnapshotOriginKey(ib, nodeRow.Guid, selfKey) }
	_, ownOnlineReported := snap.OnlineTree[nodeRow.Guid]
	available := ownOnlineReported || len(snap.OnlineTree) == 0 && snap.OnlineEmails != nil
	if missingOnlineReason == "" && (!available || slices.Contains(snap.ActiveInboundTree[nodeRow.Guid], xray.PartialInboundActivityTag)) {
		missingOnlineReason = "unavailable"
	}
	process := currentXrayProcess()
	if process == nil {
		return
	}
	hostedGuids := activeInboundGuidKeys(snap.Inbounds, tagToCentral, originGuidFor)
	tree := snap.OnlineTree
	switch {
	case tree == nil && snap.OnlineEmails != nil:
		tree = map[string][]string{selfKey: snap.OnlineEmails}
	case guidShared && len(tree) > 0:
		if _, ok := tree[nodeRow.Guid]; ok {
			tree = remapGuidTreeKey(tree, nodeRow.Guid, selfKey)
		}
	}
	tree = filterGuidTreeKeys(tree, hostedGuids)

	activeTree := normalizeActiveInboundTreeTags(snap.ActiveInboundTree, tagToCentral)
	if guidShared && len(activeTree) > 0 {
		if _, ok := activeTree[nodeRow.Guid]; ok {
			activeTree = remapGuidTreeKey(activeTree, nodeRow.Guid, selfKey)
		}
	}
	if len(activeTree) > 0 {
		activeTree = filterGuidTreeKeys(activeTree, hostedGuids)
	}
	if _, hosted := hostedGuids[selfKey]; hosted && snap.LegacyInboundActivity {
		if activeTree == nil {
			activeTree = make(map[string][]string)
		}
		activeTree[selfKey] = nil
	}
	switch {
	case poll == nil:
		process.SetNodeOnlineTree(nodeRow.Id, tree)
		process.SetNodeOnlineTotal(nodeRow.Id, ownOnlineTotal)
		process.SetNodeActiveInboundTree(nodeRow.Id, activeTree)
	case ctx.Err() != nil:
		poll.Fail(process, "canceled")
	default:
		poll.Publish(process, tree, activeTree, selfKey, ownOnlineTotal, observedAt, missingOnlineReason)
	}
}
