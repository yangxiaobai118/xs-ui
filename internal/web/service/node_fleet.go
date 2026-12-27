package service

import (
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

type NodeFleetCounts struct {
	InboundCount   int   `json:"inboundCount" example:"8"`
	ClientCount    int   `json:"clientCount" example:"100"`
	ActiveCount    int   `json:"activeCount" example:"90"`
	DisabledCount  int   `json:"disabledCount" example:"8"`
	DepletedCount  int   `json:"depletedCount" example:"2"`
	OnlineCount    int   `json:"onlineCount" example:"20"`
	OnlineComplete *bool `json:"onlineComplete,omitempty"`
}

type NodeMasterView struct {
	Counts       NodeFleetCounts      `json:"counts"`
	Telemetry    *model.NodeTelemetry `json:"telemetry,omitempty"`
	XrayVersion  string               `json:"xrayVersion,omitempty" example:"26.1.1"`
	PanelVersion string               `json:"panelVersion,omitempty" example:"v3.12.0"`
	XrayState    string               `json:"xrayState,omitempty" example:"running"`
	XrayError    string               `json:"xrayError,omitempty"`
}

type NodeOverview struct {
	Nodes  []*NodeView     `json:"nodes"`
	Master NodeMasterView  `json:"master"`
	Fleet  NodeFleetCounts `json:"fleet"`
}

// GetNodeOverview returns the fleet page projection. Per-node counts derive from
// the existing tree enrichment; the master-local bucket is left empty.
func (s *NodeService) GetNodeOverview(local *Status) (*NodeOverview, error) {
	nodes, err := s.GetNodeTree()
	if err != nil {
		return nil, err
	}
	views := make([]*NodeView, 0, len(nodes))
	fleet := NodeFleetCounts{}
	process := currentXrayProcess()
	var observations map[int]xray.NodeOnlineObservation
	var totals map[int]int
	if process != nil {
		observations = process.GetNodeOnlineObservations(time.Now())
		totals = process.GetNodeOnlineTotals()
	}
	for _, node := range nodes {
		view := toNodeView(node)
		if view == nil {
			continue
		}
		if node.Id > 0 {
			view.OnlineTotalCount = totals[node.Id]
			observation := xray.NodeOnlineObservation{Status: "unknown"}
			if sample, ok := observations[node.Id]; ok && node.Enable && node.Status == "online" {
				observation = sample
			}
			view.OnlineObservation = &observation
		}
		views = append(views, view)
		fleet.InboundCount += view.InboundCount
		fleet.ClientCount += view.ClientCount
		fleet.ActiveCount += view.ActiveCount
		fleet.DisabledCount += view.DisabledCount
		fleet.DepletedCount += view.DepletedCount
		fleet.OnlineCount += view.OnlineCount
	}
	masterCounts, err := s.localNodeFleetCounts()
	if err != nil {
		return nil, err
	}
	if selfGuid, _ := (&SettingService{}).GetPanelGuid(); selfGuid != "" {
		masterCounts.OnlineCount = len(s.onlineEmailsByGuid()[selfGuid])
	}
	fleet.InboundCount += masterCounts.InboundCount
	fleet.ClientCount += masterCounts.ClientCount
	fleet.ActiveCount += masterCounts.ActiveCount
	fleet.DisabledCount += masterCounts.DisabledCount
	fleet.DepletedCount += masterCounts.DepletedCount
	fleet.OnlineCount += masterCounts.OnlineCount
	master := NodeMasterView{Counts: masterCounts}
	if local != nil {
		master.XrayVersion = local.Xray.Version
		master.PanelVersion = local.PanelVersion
		master.XrayState = string(local.Xray.State)
		master.XrayError = local.Xray.ErrorMsg
	}
	return &NodeOverview{Nodes: views, Master: master, Fleet: fleet}, nil
}

type localNodeClientRow struct {
	Enable     bool  `gorm:"column:enable"`
	ExpiryTime int64 `gorm:"column:expiry_time"`
	Total      int64 `gorm:"column:total"`
	Up         int64 `gorm:"column:up"`
	Down       int64 `gorm:"column:down"`
}

func (s *NodeService) localNodeFleetCounts() (NodeFleetCounts, error) {
	db := database.GetDB()
	var counts NodeFleetCounts
	if err := db.Raw("SELECT COUNT(*) FROM inbounds WHERE node_id IS NULL").Scan(&counts.InboundCount).Error; err != nil {
		return counts, err
	}
	var rows []localNodeClientRow
	err := db.Raw(`
		SELECT c.enable AS enable,
		       COALESCE(ct.expiry_time, 0) AS expiry_time,
		       COALESCE(ct.total, 0) AS total,
		       COALESCE(ct.up, 0) AS up,
		       COALESCE(ct.down, 0) AS down
		FROM clients c
		LEFT JOIN client_traffics ct ON ct.email = c.email
		WHERE c.id IN (
			SELECT DISTINCT ci.client_id
			FROM client_inbounds ci
			JOIN inbounds i ON i.id = ci.inbound_id
			WHERE i.node_id IS NULL
		)`).Scan(&rows).Error
	if err != nil {
		return counts, err
	}
	now := time.Now().UnixMilli()
	for _, row := range rows {
		counts.ClientCount++
		depleted := (row.ExpiryTime > 0 && row.ExpiryTime <= now) ||
			(row.Total > 0 && row.Down >= 0 && row.Up >= row.Total-row.Down) ||
			(row.Total > 0 && row.Up >= 0 && row.Down >= row.Total-row.Up)
		switch {
		case depleted:
			counts.DepletedCount++
		case !row.Enable:
			counts.DisabledCount++
		default:
			counts.ActiveCount++
		}
	}
	return counts, nil
}
