package database

import (
	"errors"

	"gorm.io/gorm"
)

// PostgreSQL scopes advisory keys to a database; share the key with maintenance locks.
const postgresMaintenanceKey int64 = 0x3378756964626d74

const postgresMaintenanceWorkKey int64 = postgresMaintenanceKey + 1

var ErrMaintenanceBusy = errors.New("database maintenance lock is busy; the database is in use by another process")

// LockPostgresWriter keeps a conflicting transaction protected while maintenance runs.
func LockPostgresWriter(tx *gorm.DB) error {
	if tx.Error != nil {
		return tx.Error
	}
	if tx.Name() != DialectPostgres {
		return nil
	}
	var locked bool
	if err := tx.Raw("SELECT pg_try_advisory_xact_lock_shared(?)", postgresMaintenanceKey).Scan(&locked).Error; err != nil {
		return err
	}
	if !locked {
		return ErrMaintenanceBusy
	}
	if err := tx.Raw("SELECT pg_try_advisory_xact_lock_shared(?)", postgresMaintenanceWorkKey).Scan(&locked).Error; err != nil {
		return err
	}
	if !locked {
		return ErrMaintenanceBusy
	}
	return nil
}

// RecordInboundMoveReplicaChangeTx is a no-op because xs-ui has no replica ledger.
func RecordInboundMoveReplicaChangeTx(*gorm.DB, int, int, int) error { return nil }
