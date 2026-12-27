package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestBoundNodeDeleteUsesOriginalIdentity(t *testing.T) {
	setupBulkDB(t)
	client := model.Client{
		Email: "bound@test", Password: "secret", SubID: "bound-sub",
		Enable: false, CreatedAt: time.Now().UnixMilli(),
	}
	ib := mkInbound(t, 52200, model.Trojan, clientsSettings(t, []model.Client{client}))
	svc := &ClientService{}
	if err := svc.SyncInbound(nil, ib.Id, []model.Client{client}); err != nil {
		t.Fatal(err)
	}
	record, err := svc.GetRecordByEmail(nil, client.Email)
	if err != nil {
		t.Fatal(err)
	}
	identity := record.ClientDeleteIdentity()
	if identity == "" {
		t.Fatal("fixture has no portable delete identity")
	}
	if _, _, err := svc.BindNodeClientDelete(context.Background(), client.Email, "not-the-identity"); !errors.Is(err, ErrNodeDeleteBindingMismatch) {
		t.Fatalf("mismatched binding err = %v, want %v", err, ErrNodeDeleteBindingMismatch)
	}
	recordID, version, err := svc.BindNodeClientDelete(context.Background(), client.Email, identity)
	if err != nil {
		t.Fatal(err)
	}
	if recordID != record.Id || version != record.ClientDeleteVersion() {
		t.Fatalf("binding = (%d, %q), want (%d, %q)", recordID, version, record.Id, record.ClientDeleteVersion())
	}
	if _, err := svc.DeleteBoundNodeClient(context.Background(), &InboundService{}, client.Email, version, recordID); err != nil {
		t.Fatalf("bound delete: %v", err)
	}
	if _, err := svc.GetRecordByEmail(nil, client.Email); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("record after bound delete = %v, want not found", err)
	}
	if _, err := svc.DeleteBoundNodeClient(context.Background(), &InboundService{}, client.Email, version, recordID); !IsClientAlreadyAbsent(err) {
		t.Fatalf("replay err = %v, want client already absent", err)
	}
}
