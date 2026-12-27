package service

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestListGroupClientsPagesAndFrozenSelection(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	var staff []int
	for i := 0; i < 230; i++ {
		group := "previous"
		if i < 120 {
			group = "staff"
		}
		client := &model.ClientRecord{Email: "group-client-" + strconv.Itoa(i) + "@example.com", Group: group, Enable: true}
		if err := db.Create(client).Error; err != nil {
			t.Fatal(err)
		}
		if group == "staff" {
			staff = append(staff, client.Id)
		}
	}
	svc := &ClientService{}
	page, err := svc.ListGroupClients(context.Background(), GroupClientPageParams{Group: "staff", Mode: "remove", Page: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 120 || len(page.Items) != 20 {
		t.Fatalf("second page = %d rows out of %d", len(page.Items), page.Total)
	}
	frozen, err := svc.ListGroupClients(context.Background(), GroupClientPageParams{Group: "staff", Mode: "add", Freeze: true})
	if err != nil {
		t.Fatal(err)
	}
	if frozen.Total != 110 || frozen.ScopeToken == "" {
		t.Fatalf("frozen add scope = %+v", frozen)
	}
	affected, err := svc.ChangeGroupSelection(context.Background(), "staff", "remove", GroupClientSelection{Mode: "explicit", ClientIDs: []int{staff[0], staff[0]}})
	if err != nil {
		t.Fatal(err)
	}
	if affected != 1 {
		t.Fatalf("affected = %d, want 1", affected)
	}
}
