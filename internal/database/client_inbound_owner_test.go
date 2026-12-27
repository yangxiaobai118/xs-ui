package database

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestClientInboundOwnerGuardRejectsUnownedMembership(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XSUI_DB_FOLDER", dir)
	t.Cleanup(func() { _ = CloseDB() })
	if err := InitDB(filepath.Join(dir, "guard.db")); err != nil {
		t.Fatal(err)
	}
	db := GetDB()
	ib1 := &model.Inbound{UserId: 1, Tag: "guard-1", Enable: true, Port: 18441, Protocol: model.VLESS, Settings: `{"clients":[]}`}
	ib2 := &model.Inbound{UserId: 1, Tag: "guard-2", Enable: true, Port: 18442, Protocol: model.VLESS, Settings: `{"clients":[]}`}
	if err := db.Create(ib1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(ib2).Error; err != nil {
		t.Fatal(err)
	}
	owner1 := &model.ClientRecord{Email: "guard-owner-1@test"}
	owner2 := &model.ClientRecord{Email: "guard-owner-2@test"}
	if err := db.Create(owner1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(owner2).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO client_inbounds (client_id, inbound_id) VALUES (?, ?)", owner1.Id, ib1.Id).Error; err != nil {
		t.Fatalf("valid owner insert rejected: %v", err)
	}
	if err := db.Exec("UPDATE client_inbounds SET client_id = ? WHERE client_id = ? AND inbound_id = ?", owner2.Id, owner1.Id, ib1.Id).Error; err != nil {
		t.Fatalf("valid owner update rejected: %v", err)
	}
	if err := db.Delete(owner1).Error; err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO client_inbounds (client_id, inbound_id) VALUES (?, ?)", []any{owner1.Id, ib2.Id}},
		{"UPDATE client_inbounds SET client_id = ? WHERE client_id = ? AND inbound_id = ?", []any{owner1.Id, owner2.Id, ib1.Id}},
	} {
		if err := db.Exec(stmt.sql, stmt.args...).Error; err == nil || !strings.Contains(err.Error(), "membership has no owner") {
			t.Fatalf("unexpected owner guard result: %v", err)
		}
	}
}
