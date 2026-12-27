package service

import (
	"context"
	"errors"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

var (
	ErrNodePresenceReportTooLarge    = errors.New("node online report exceeds the size limit")
	ErrNodePresenceReportMalformed   = errors.New("node online report is malformed")
	ErrNodePresenceReportUnavailable = errors.New("node online report unavailable")
)

// HeartbeatOnlineReport returns this panel's own online report for a node heartbeat.
func (*InboundService) HeartbeatOnlineReport(guid string, now time.Time) xray.NodeOnlineReport {
	if process := currentXrayProcess(); process != nil {
		return process.NodeOnlineReport(guid, now, onlineGracePeriodMs)
	}
	return xray.NodeOnlineReport{}
}

func (*InboundService) BeginNodePresencePoll(nodeID int) xray.NodeOnlinePoll {
	if process := currentXrayProcess(); process != nil {
		return process.BeginNodeOnlinePresencePoll(nodeID)
	}
	return xray.NodeOnlinePoll{}
}

// PublishNodePresence applies a node's heartbeat online report to the local online view.
func (*InboundService) PublishNodePresence(_ context.Context, node *model.Node, poll xray.NodeOnlinePoll, guid string, report *xray.NodeOnlineReport, sent time.Time) error {
	if node == nil || report == nil || guid == "" {
		return ErrNodePresenceReportUnavailable
	}
	process := currentXrayProcess()
	if process == nil {
		return nil
	}
	tree := make(map[string][]string, len(report.Hosts))
	active := make(map[string][]string, len(report.Hosts))
	hostTimes := make(map[string]time.Time, len(report.Hosts))
	for key, host := range report.Hosts {
		at := sent.Add(-time.Duration(host.AgeMs) * time.Millisecond)
		hostTimes[key] = at
		tree[key] = host.Emails
		active[key] = host.Active
	}
	own := report.Hosts[guid]
	poll.PublishPresence(process, tree, active, guid, len(own.Emails), sent, hostTimes, !own.Coverage)
	return nil
}
