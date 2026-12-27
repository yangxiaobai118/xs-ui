package service

import (
	"context"
	"slices"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func (s *InboundService) mergeNodeTrafficWithAuthority(ctx context.Context, nodeID int, snap *runtime.TrafficSnapshot, dirty, justPushed bool,
	sampledNode *model.Node, poll *xray.NodeOnlinePoll, observedAt time.Time, stamp *NodeMovePollStamp,
	authority *NodeSnapshotAuthority, publish func(*runtime.TrafficSnapshot),
) (bool, error) {
	var changed bool
	generation := database.ConnectionGeneration()
	var err error
	for attempt := 0; attempt < nodeAccountingAttempts; attempt++ {
		attemptSnapshot := cloneNodeAccountingInput(snap)
		changed = false
		err = submitTrafficWriteContext(ctx, func() error {
			if database.ConnectionGeneration() != generation {
				return ErrDatabaseRestoring
			}
			if stamp != nil {
				current, err := ReadNodeMovePollStamp(ctx, nodeID)
				if err != nil {
					return err
				}
				if stamp.nodeID != nodeID || current.generation != stamp.generation || !slices.Equal(current.jobs, stamp.jobs) {
					return ErrStaleInboundMovePoll
				}
			}
			var mergeErr error
			changed, mergeErr = s.mergeNodeTrafficLocked(ctx, nodeID, attemptSnapshot, dirty, justPushed, sampledNode, poll, observedAt, authority)
			if mergeErr == nil && snap != nil {
				publishNodeAccountingInput(snap, attemptSnapshot)
			}
			if mergeErr == nil && authority != nil && authority.metrics != nil && publish != nil && ctx.Err() == nil {
				publish(authority.metrics)
			}
			return mergeErr
		})
		if !isNodeAccountingConflict(err) || attempt == nodeAccountingAttempts-1 {
			break
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 15 * time.Millisecond)
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-timer.C:
		}
		timer.Stop()
		if ctx.Err() != nil {
			err = ctx.Err()
			break
		}
	}
	return changed, err
}

func (s *InboundService) mergeNodeTrafficLocked(ctx context.Context, nodeID int, snap *runtime.TrafficSnapshot, dirty, justPushed bool,
	sampledNode *model.Node, poll *xray.NodeOnlinePoll, observedAt time.Time, authority *NodeSnapshotAuthority,
) (bool, error) {
	nodeSnapshotMergeMu.Lock()
	defer nodeSnapshotMergeMu.Unlock()
	if authority != nil {
		reset, err := authority.lockReset()
		if err != nil {
			return false, err
		}
		defer reset()
	}

	db := database.GetDB()
	fenced := false
	var row model.Node
	if authority != nil {
		loaded, err := loadNodeMergeScope(db.WithContext(ctx), nodeID, sampledNode)
		if err != nil {
			return false, err
		}
		row = loaded
		fenced = !authority.MayAdopt() || !authority.permitsConfig(row)
	}
	if fenced {
		metrics, locked, current, err := mergeFencedNodeUsage(ctx, db, sampledNode, snap, authority, poll, observedAt)
		if err != nil {
			return false, err
		}
		authority.metrics = metrics
		if authority.matchesCleanPhase(locked) {
			authority.observedFresh(current)
		}
		return false, nil
	}

	changed, err := s.setRemoteTrafficObserved(ctx, nodeID, snap, dirty, justPushed, poll)
	if err != nil {
		return false, err
	}
	if authority == nil {
		return changed, nil
	}
	authority.metrics = snap
	current, currentErr := loadCurrentNodeScope(ctx, sampledNode)
	if currentErr == nil {
		if authority.matchesCleanPhase(current) {
			authority.observedFresh(current)
		}
		if authority.adopt && current.InboundsAdoptedAt == 0 {
			fences, fenceErr := readNodeMoveFences(db.WithContext(ctx), nodeID)
			if fenceErr == nil && len(fences.inbounds) == 0 {
				_ = db.WithContext(ctx).Model(&model.Node{}).Where("id = ? AND inbounds_adopted_at = 0", nodeID).
					UpdateColumn("inbounds_adopted_at", time.Now().Unix()).Error
			}
		}
		if snap != nil && snap.StructuralRevision == "" && len(authority.domains) != 0 {
			if bound, bindErr := bindLegacyCounterDomains(db.WithContext(ctx), nodeID, authority.domains); bindErr == nil {
				authority.rememberLegacyCounters(current, bound)
			}
		}
	}
	return changed, nil
}
