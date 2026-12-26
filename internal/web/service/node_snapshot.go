package service

import (
	"context"
	"database/sql"

	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
)

// readNodeSnapshot reads a consistent node view without blocking SQLite writers.
func readNodeSnapshot(db *gorm.DB, read func(*gorm.DB) error) error {
	if db.Name() != database.DialectSQLite {
		return db.Transaction(read, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	}
	return db.Connection(func(conn *gorm.DB) error {
		conn = conn.Session(&gorm.Session{NewDB: true})
		if err := conn.Exec("BEGIN DEFERRED").Error; err != nil {
			return err
		}
		committed := false
		defer func() {
			if !committed {
				_ = conn.WithContext(context.Background()).Exec("ROLLBACK").Error
			}
		}()
		if err := read(conn); err != nil {
			return err
		}
		if err := conn.Exec("COMMIT").Error; err != nil {
			return err
		}
		committed = true
		return nil
	})
}
