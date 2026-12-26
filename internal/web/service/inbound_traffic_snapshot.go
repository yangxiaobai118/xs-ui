package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

var (
	ErrSnapshotInvalidRequest = errors.New("invalid snapshot request")
	ErrSnapshotPartStale      = errors.New("snapshot structure part is stale")
)

// GetNodeTrafficSnapshot returns a complete v1 snapshot for node reconciliation.
func (s *InboundService) GetNodeTrafficSnapshot(ctx context.Context, userID int, knownRevision, knownStructureRevision string, omitLastOnline bool, structureMode string) (*runtime.NodeTrafficSnapshotV1, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if structureMode != "" && structureMode != runtime.SnapshotStructureModePartsV1 {
		return nil, ErrSnapshotInvalidRequest
	}
	db := database.GetDB()
	if ctx != nil {
		db = db.WithContext(ctx)
	}
	inbounds, err := s.GetInbounds(userID)
	if err != nil {
		return nil, err
	}
	guid := s.panelGuid()
	snap := &runtime.NodeTrafficSnapshotV1{
		Version:        1,
		InboundTraffic: make([]runtime.NodeInboundTraffic, 0, len(inbounds)),
		Clients:        make([]runtime.NodeClientTraffic, 0),
		Structure:      &runtime.NodeSnapshotStructure{Attachments: make([]runtime.NodeSnapshotAttachment, 0)},
	}
	for _, inbound := range inbounds {
		if inbound == nil {
			continue
		}
		snap.InboundTraffic = append(snap.InboundTraffic, runtime.NodeInboundTraffic{ID: inbound.Id, Up: inbound.Up, Down: inbound.Down})
		normalizeSnapshotInbound(inbound, guid)
		if structureMode == runtime.SnapshotStructureModePartsV1 {
			revision := snapshotInboundRevision(inbound)
			snap.Structure.InboundRefs = append(snap.Structure.InboundRefs, runtime.NodeSnapshotInboundRef{
				ID: inbound.Id, Token: snapshotInboundPartToken(database.ConnectionGeneration(), guid, userID, inbound.Id, revision),
			})
		} else {
			snap.Structure.Inbounds = append(snap.Structure.Inbounds, inbound)
		}
	}
	owned := db.Table("inbounds").Select("id").Where("user_id = ?", userID)
	attached := db.Table("clients c").Select("c.email").Where(
		"c.email <> ? AND EXISTS (SELECT 1 FROM client_inbounds ci JOIN inbounds ib ON ib.id = ci.inbound_id WHERE ib.user_id = ? AND ci.client_id = c.id)",
		"", userID,
	)
	if err := db.Model(&xray.ClientTraffic{}).Select("id, inbound_id, email, enable, up, down, total, expiry_time, reset, reset_day, reset_weekday, reset_max, reset_count, last_online").
		Where("inbound_id IN (?) OR email IN (?)", owned, attached).Order("id").Find(&snap.Clients).Error; err != nil {
		return nil, err
	}
	if err := db.Table("client_inbounds ci").
		Select("ci.inbound_id, c.email").
		Joins("JOIN clients c ON c.id = ci.client_id").
		Joins("JOIN inbounds ib ON ib.id = ci.inbound_id").
		Where("ib.user_id = ?", userID).
		Order("ci.inbound_id, ci.client_id").
		Scan(&snap.Structure.Attachments).Error; err != nil {
		return nil, err
	}
	snap.OnlineTree = s.GetOnlineClientsByGuid()
	if len(snap.OnlineTree) == 0 {
		snap.OnlineEmails = s.GetOnlineClients()
	}
	snap.ActiveInboundTree = s.GetActiveInboundsByGuid()
	if !omitLastOnline {
		snap.LastOnlineMap = map[string]int64{}
		var rows []struct {
			Email      string
			LastOnline int64
		}
		if err := db.Model(&xray.ClientTraffic{}).Select("email, last_online").
			Where("last_online > 0").Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			snap.LastOnlineMap[row.Email] = row.LastOnline
		}
	}
	hashInput := struct {
		Structure         *runtime.NodeSnapshotStructure
		InboundTraffic    []runtime.NodeInboundTraffic
		Clients           []runtime.NodeClientTraffic
		OnlineEmails      []string
		OnlineTree        map[string][]string
		ActiveInboundTree map[string][]string
	}{snap.Structure, snap.InboundTraffic, snap.Clients, snap.OnlineEmails, snap.OnlineTree, snap.ActiveInboundTree}
	raw, err := json.Marshal(hashInput)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	snap.Revision = hex.EncodeToString(sum[:])
	structureRaw, err := json.Marshal(snap.Structure)
	if err != nil {
		return nil, err
	}
	structureSum := sha256.Sum256(structureRaw)
	structureRevision := hex.EncodeToString(structureSum[:])
	if knownStructureRevision != "" {
		snap.StructureRevision = structureRevision
		if knownStructureRevision == structureRevision {
			snap.Structure = nil
		}
	} else if knownRevision != "" && knownRevision == snap.Revision {
		snap.Structure = nil
	}
	return snap, nil
}

func (s *InboundService) GetNodeTrafficSnapshotPart(ctx context.Context, userID, inboundID int, partToken string) (*model.Inbound, error) {
	if inboundID <= 0 || !isValidSnapshotPartToken(partToken) {
		return nil, ErrSnapshotInvalidRequest
	}
	db := database.GetDB()
	if ctx != nil {
		db = db.WithContext(ctx)
	}
	var inbound model.Inbound
	if err := db.Where("user_id = ? AND id = ?", userID, inboundID).Take(&inbound).Error; err != nil {
		return nil, ErrSnapshotPartStale
	}
	guid := s.panelGuid()
	normalizeSnapshotInbound(&inbound, guid)
	revision := snapshotInboundRevision(&inbound)
	expected := snapshotInboundPartToken(database.ConnectionGeneration(), guid, userID, inbound.Id, revision)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(partToken)) != 1 {
		return nil, ErrSnapshotPartStale
	}
	return &inbound, nil
}

func isValidSnapshotPartToken(token string) bool {
	if len(token) != sha256.Size*2 {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func snapshotInboundPartToken(dbGen uint64, guid string, userID, inboundID int, revision string) string {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, value := range []any{"snapshot-inbound-part-v1", dbGen, guid, userID, inboundID, revision} {
		_ = enc.Encode(value)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func snapshotInboundRevision(inbound *model.Inbound) string {
	if inbound == nil {
		return ""
	}
	raw, _ := json.Marshal(inbound)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func normalizeSnapshotInbound(inbound *model.Inbound, guid string) {
	if inbound == nil {
		return
	}
	inbound.Up = 0
	inbound.Down = 0
	inbound.ClientStats = nil
	if inbound.OriginNodeGuid == "" && inbound.NodeID == nil {
		inbound.OriginNodeGuid = guid
	}
}
