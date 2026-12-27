package service

import (
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

type snapshotInboundVersion struct {
	ID               int
	SnapshotRevision string
	Up               int64
	Down             int64
}

type snapshotMembershipVersion struct {
	model.ClientInbound
	SnapshotRevision string
}
