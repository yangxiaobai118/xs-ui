package database

import (
	"time"

	"gorm.io/gorm"
)

var postgresStartupDelays = [...]time.Duration{0, 2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second, 30 * time.Second}

// migratePostgresRestoreState keeps the restore barrier outside application schemas.
func migratePostgresRestoreState(conn *gorm.DB) error {
	var exists bool
	if err := conn.Raw("SELECT to_regnamespace(?) IS NOT NULL", PostgresMaintenanceSchema).Scan(&exists).Error; err != nil {
		return err
	}
	if !exists {
		if err := conn.Exec("CREATE SCHEMA IF NOT EXISTS " + PostgresMaintenanceSchema).Error; err != nil {
			return err
		}
	}
	return conn.Exec("CREATE TABLE IF NOT EXISTS " + postgresRestoreStateTable +
		" (id smallint PRIMARY KEY CHECK (id = 1), app_schema text NOT NULL)").Error
}
