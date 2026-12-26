package service

import (
	"context"

	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/inboundmove"
)

func inboundMoveTxContext(tx *gorm.DB) context.Context {
	if tx != nil && tx.Statement != nil && tx.Statement.Context != nil {
		return tx.Statement.Context
	}
	return context.Background()
}

func checkInboundMoveFence(tx *gorm.DB, inboundID int) error {
	return inboundmove.CheckInboundFence(inboundMoveTxContext(tx), tx, inboundID)
}
