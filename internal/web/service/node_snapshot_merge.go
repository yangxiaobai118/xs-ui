package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sync"

	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
)

var nodeSnapshotMergeMu sync.Mutex

type nodeMergeCache struct {
	db       *gorm.DB
	revision string
	central  []model.Inbound
}

type snapshotClientVersion struct {
	ClientID         int
	SnapshotRevision string
	Elsewhere        bool
}

func masterSnapshotClientVersions(db *gorm.DB, nodeID int) ([]snapshotClientVersion, error) {
	var clients []snapshotClientVersion
	elsewhereExpr := `EXISTS (
		SELECT 1 FROM client_inbounds other
		JOIN inbounds host ON host.id = other.inbound_id
		WHERE other.client_id = c.id AND (host.node_id IS NULL OR host.node_id <> ?)
	)`
	if db.Name() == database.DialectPostgres {
		// Explicit IS TRUE allows PostgreSQL to hash outside inbound IDs and probe
		// client_inbounds per attached client instead of scanning an ID array linearly.
		elsewhereExpr = `(SELECT 1 FROM client_inbounds other
		WHERE other.client_id = c.id
		  AND (other.inbound_id IN (
		    SELECT id FROM inbounds WHERE node_id IS NULL OR node_id <> ?
		  )) IS TRUE
		LIMIT 1) IS NOT NULL`
	}
	err := db.Raw(`SELECT c.id AS client_id, c.snapshot_revision, `+elsewhereExpr+` AS elsewhere
	FROM (
		SELECT DISTINCT ci.client_id FROM client_inbounds ci
		JOIN inbounds ib ON ib.id = ci.inbound_id WHERE ib.node_id = ?
	) attached JOIN clients c ON c.id = attached.client_id
	ORDER BY c.id`, nodeID, nodeID).Scan(&clients).Error
	return clients, err
}

// fullMasterSnapshotMemberships is the compatibility path when an inbound's
// token is missing or invalid. It is also the baseline for the revision benchmark.
func fullMasterSnapshotMemberships(db *gorm.DB, nodeID int) ([]snapshotMembershipVersion, error) {
	var links []snapshotMembershipVersion
	err := db.Table("client_inbounds ci").Select("ci.*, c.snapshot_revision").
		Joins("JOIN clients c ON c.id = ci.client_id").
		Joins("JOIN inbounds ib ON ib.id = ci.inbound_id").
		Where("ib.node_id = ?", nodeID).Order("ci.inbound_id, ci.client_id").Scan(&links).Error
	return links, err
}

// Database revisions validate both sides before a structural cache can be reused.
func masterSnapshotRevision(db *gorm.DB, nodeID int, snap *runtime.TrafficSnapshot, node *model.Node, selfKey string) (string, []snapshotInboundVersion, bool, error) {
	if snap.StructuralRevision == "" {
		return "", nil, false, nil
	}
	var inboundRows []struct {
		ID                 int
		SnapshotRevision   string
		Up, Down           int64
		MembershipRevision string
	}
	if err := db.Table("inbounds ib").
		Select("ib.id, ib.snapshot_revision, ib.up, ib.down, COALESCE(m.revision, '') AS membership_revision").
		Joins("LEFT JOIN inbound_membership_revisions m ON m.inbound_id = ib.id").
		Where("ib.node_id = ?", nodeID).Order("ib.id").Scan(&inboundRows).Error; err != nil {
		return "", nil, false, err
	}
	var versions []snapshotInboundVersion
	var membershipTokens []string
	valid := true
	for _, row := range inboundRows {
		versions = append(versions, snapshotInboundVersion{ID: row.ID, SnapshotRevision: row.SnapshotRevision, Up: row.Up, Down: row.Down})
		membershipTokens = append(membershipTokens, row.MembershipRevision)
		if token, err := hex.DecodeString(row.MembershipRevision); err != nil || len(token) != 16 {
			valid = false
		}
	}
	clients, err := masterSnapshotClientVersions(db, nodeID)
	if err != nil {
		return "", nil, false, err
	}
	var memberships any = membershipTokens
	mode := "membership-v1"
	if !valid {
		mode = "full-memberships"
		memberships, err = fullMasterSnapshotMemberships(db, nodeID)
		if err != nil {
			return "", nil, false, err
		}
	}
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	ids := make([]int, 0, len(snap.Inbounds))
	for _, ib := range snap.Inbounds {
		if ib != nil {
			ids = append(ids, ib.Id)
		}
	}
	structural := append([]snapshotInboundVersion(nil), versions...)
	for i := range structural {
		structural[i].Up = 0
		structural[i].Down = 0
	}
	aliases := append([]string(nil), snap.ManagedAliases...)
	slices.Sort(aliases)
	for _, v := range []any{snap.StructuralRevision, node.Guid, node.InboundSyncMode, node.InboundTags, selfKey, ids, aliases, structural, mode, memberships, clients} {
		if err := enc.Encode(v); err != nil {
			return "", nil, false, err
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), versions, valid, nil
}

func (s *InboundService) RetainNodeSnapshotCaches(nodes []*model.Node) error {
	active := make(map[int]bool, len(nodes))
	for _, node := range nodes {
		active[node.Id] = node.Enable && node.Status == "online"
	}
	return submitTrafficWrite(func() error {
		nodeSnapshotMergeMu.Lock()
		defer nodeSnapshotMergeMu.Unlock()
		for id := range s.snapshotMerges {
			if !active[id] {
				delete(s.snapshotMerges, id)
			}
		}
		return nil
	})
}
