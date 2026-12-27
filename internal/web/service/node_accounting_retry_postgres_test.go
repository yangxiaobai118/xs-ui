package service

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/yangxiaobai118/xs-ui/v3/internal/testpg"
)

func TestNodeAccountingRetriesRealPostgresSerializationConflict(t *testing.T) {
	if os.Getenv("XSUI_DB_TYPE") != "postgres" || strings.TrimSpace(os.Getenv("XSUI_DB_DSN")) == "" {
		t.Skip("set XSUI_DB_TYPE=postgres and XSUI_DB_DSN to run the PostgreSQL serialization retry test")
	}
	cleanup, err := testpg.IsolatePackage("node_accounting_retry")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	db, err := gorm.Open(postgres.Open(os.Getenv("XSUI_DB_DSN")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open PostgreSQL: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec("CREATE TABLE node_accounting_retry_probe (id integer PRIMARY KEY, value integer NOT NULL)").Error; err != nil {
		t.Fatalf("create probe table: %v", err)
	}
	if err := db.Exec("INSERT INTO node_accounting_retry_probe (id, value) VALUES (1, 0)").Error; err != nil {
		t.Fatalf("seed probe row: %v", err)
	}

	blocker := db.Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if blocker.Error != nil {
		t.Fatalf("begin blocker: %v", blocker.Error)
	}
	var lockedValue int
	if err := blocker.Raw("SELECT value FROM node_accounting_retry_probe WHERE id = 1").Scan(&lockedValue).Error; err != nil {
		_ = blocker.Rollback().Error
		t.Fatalf("blocker read: %v", err)
	}
	if err := blocker.Exec("UPDATE node_accounting_retry_probe SET value = value + 10 WHERE id = 1").Error; err != nil {
		_ = blocker.Rollback().Error
		t.Fatalf("blocker update: %v", err)
	}

	blockerDone := make(chan struct{})
	go func() {
		defer close(blockerDone)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var waiting bool
			err := db.Raw(`SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE pid <> pg_backend_pid()
				  AND wait_event_type = 'Lock'
				  AND query LIKE '%UPDATE node_accounting_retry_probe%')`).Scan(&waiting).Error
			if err == nil && waiting {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		_ = blocker.Commit().Error
	}()

	var attempts atomic.Int32
	var sawConflict atomic.Bool
	err = runNodeAccountingAttempts(context.Background(), func() error {
		attempts.Add(1)
		tx := db.Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if tx.Error != nil {
			return tx.Error
		}
		var value int
		if err := tx.Raw("SELECT value FROM node_accounting_retry_probe WHERE id = 1").Scan(&value).Error; err != nil {
			_ = tx.Rollback().Error
			return err
		}
		if err := tx.Exec("UPDATE node_accounting_retry_probe SET value = value + 1 WHERE id = 1").Error; err != nil {
			_ = tx.Rollback().Error
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "40001" {
				sawConflict.Store(true)
			}
			return err
		}
		err := tx.Commit().Error
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "40001" {
			sawConflict.Store(true)
		}
		return err
	})
	<-blockerDone
	if err != nil {
		t.Fatalf("retryable accounting failed: %v", err)
	}
	if !sawConflict.Load() {
		t.Fatal("first attempt did not observe PostgreSQL 40001")
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want 2", got)
	}
	var value int
	if err := db.Raw("SELECT value FROM node_accounting_retry_probe WHERE id = 1").Scan(&value).Error; err != nil {
		t.Fatal(err)
	}
	if value != 11 {
		t.Fatalf("value = %d, want 11 (one committed increment)", value)
	}
}
