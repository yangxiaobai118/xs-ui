package job

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/logger"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"
)

const (
	nodeRoutingSyncTimeout    = 45 * time.Second
	nodeRoutingRetryInterval  = time.Minute
	nodeRoutingVerifyInterval = 5 * time.Minute
)

type nodeRoutingAttempt struct {
	at   time.Time
	hash string
}

// NodeRoutingSyncJob delivers shared routing rules to selected nodes and removes
// them from nodes that left the selection.
type NodeRoutingSyncJob struct {
	nodeService    service.NodeService
	settingService service.SettingService
	running        sync.Mutex
	attempts       map[int]nodeRoutingAttempt
}

func NewNodeRoutingSyncJob() *NodeRoutingSyncJob {
	return &NodeRoutingSyncJob{attempts: map[int]nodeRoutingAttempt{}}
}

func (j *NodeRoutingSyncJob) Run() {
	if !j.running.TryLock() {
		return
	}
	defer j.running.Unlock()

	mgr := runtime.GetManager()
	if mgr == nil {
		return
	}
	nodes, err := j.nodeService.ListOperational()
	if err != nil {
		logger.Warning("node routing sync: load nodes failed:", err)
		return
	}
	rules, hash, err := j.nodeService.SharedRoutingPolicy()
	if err != nil {
		logger.Warning("node routing sync: read the shared rules failed:", err)
		return
	}
	guid, err := j.settingService.GetPanelGuid()
	if err != nil || guid == "" {
		return
	}
	now := time.Now()
	for _, node := range nodes {
		if !node.Enable || node.Status != "online" {
			continue
		}
		if !node.SharedRouting && node.RoutingHash == "" && node.RoutingError == "" {
			continue
		}
		var wantRules []map[string]any
		wantHash := ""
		if node.SharedRouting {
			wantRules, wantHash = rules, hash
		}
		wait := nodeRoutingRetryInterval
		if node.RoutingHash == wantHash && node.RoutingError == "" {
			wait = nodeRoutingVerifyInterval
		}
		if attempt, ok := j.attempts[node.Id]; ok && attempt.hash == wantHash && now.Sub(attempt.at) < wait {
			continue
		}
		j.attempts[node.Id] = nodeRoutingAttempt{at: now, hash: wantHash}
		remote, err := mgr.RemoteFor(node)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), nodeRoutingSyncTimeout)
		err = j.nodeService.DeliverSharedRouting(ctx, remote, node, guid, wantRules)
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) {
			logger.Debugf("node routing sync: node_id=%d: %v", node.Id, err)
		}
	}
}
