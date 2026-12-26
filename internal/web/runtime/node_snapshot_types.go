package runtime

import "github.com/yangxiaobai118/xs-ui/v3/internal/database/model"

const SnapshotStructureModePartsV1 = "parts-v1"

type NodeSnapshotInboundRef struct {
	ID    int    `json:"id" example:"1"`
	Token string `json:"token" example:"0000000000000000000000000000000000000000000000000000000000000001"`
}

type NodeSnapshotAttachment struct {
	InboundID int    `json:"inboundId" example:"1"`
	Email     string `json:"email" example:"user1"`
}

type NodeSnapshotStructure struct {
	Inbounds    []*model.Inbound         `json:"inbounds"`
	InboundRefs []NodeSnapshotInboundRef `json:"inboundRefs,omitempty"`
	Attachments []NodeSnapshotAttachment `json:"attachments"`
}

type NodeInboundTraffic struct {
	ID   int   `json:"id" example:"1"`
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

type NodeClientTraffic struct {
	ID           int    `json:"id" example:"14825"`
	InboundID    int    `json:"inboundId" example:"1"`
	Email        string `json:"email" example:"user1"`
	Enable       bool   `json:"enable" example:"true"`
	Up           int64  `json:"up" example:"1048576"`
	Down         int64  `json:"down" example:"2097152"`
	Total        int64  `json:"total" example:"10737418240"`
	ExpiryTime   int64  `json:"expiryTime" example:"1735689600000"`
	Reset        int    `json:"reset"`
	ResetDay     int    `json:"resetDay"`
	ResetWeekday int    `json:"resetWeekday"`
	ResetMax     int    `json:"resetMax"`
	ResetCount   int    `json:"resetCount"`
	LastOnline   int64  `json:"lastOnline" example:"1735680000000"`
}

type NodeTrafficSnapshotV1 struct {
	Version           int                    `json:"version" example:"1"`
	Revision          string                 `json:"revision"`
	StructureRevision string                 `json:"structureRevision,omitempty"`
	Structure         *NodeSnapshotStructure `json:"structure,omitempty"`
	InboundTraffic    []NodeInboundTraffic   `json:"inboundTraffic"`
	Clients           []NodeClientTraffic    `json:"clients"`
	OnlineEmails      []string               `json:"onlineEmails"`
	OnlineTree        map[string][]string    `json:"onlineTree"`
	ActiveInboundTree map[string][]string    `json:"activeInboundTree"`
	LastOnlineMap     map[string]int64       `json:"lastOnlineMap"`
}
