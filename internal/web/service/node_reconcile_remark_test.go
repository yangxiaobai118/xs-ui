package service

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestReconcileInboundRemarkFencesProtectedMembership(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()

	inbound := &model.Inbound{
		UserId:   1,
		Tag:      "guarded-remark-test",
		Remark:   "old",
		Protocol: "vless",
		Port:     443,
		Settings: `{"clients":[{"email":"settings@example.com"}]}`,
	}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	client := &model.ClientRecord{Email: "normalized@example.com"}
	if err := db.Create(client).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: client.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatal(err)
	}

	svc := &InboundService{}
	for _, email := range []string{"settings@example.com", "normalized@example.com"} {
		if err := svc.ReconcileInboundRemark(1, inbound.Id, inbound.Tag, "blocked", []string{email}); !errors.Is(err, ErrInboundDeleteFence) {
			t.Fatalf("protected email %q: err = %v, want ErrInboundDeleteFence", email, err)
		}
	}
	var stored model.Inbound
	if err := db.First(&stored, inbound.Id).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Remark != "old" {
		t.Fatalf("remark changed after blocked update: %q", stored.Remark)
	}

	if err := svc.ReconcileInboundRemark(1, inbound.Id, inbound.Tag, "new", []string{"unrelated@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&stored, inbound.Id).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Remark != "new" {
		t.Fatalf("remark = %q, want new", stored.Remark)
	}
	if err := svc.ReconcileInboundRemark(1, inbound.Id, "wrong-tag", "again", []string{"unrelated@example.com"}); !errors.Is(err, ErrInboundDeleteFence) {
		t.Fatalf("tag mismatch: err = %v, want ErrInboundDeleteFence", err)
	}
}
