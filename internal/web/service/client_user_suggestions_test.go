package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestListUserSuggestionsFiltersLiteralLikeAndCaps(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	seeds := []model.ClientRecord{
		{Email: "literal_%@test"},
		{Email: "literal_ab@test"},
	}
	if err := db.Create(&seeds).Error; err != nil {
		t.Fatal(err)
	}
	result, err := (&ClientService{}).ListUserSuggestions(context.Background(), " LITERAL_% ")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Emails) != 1 || result.Emails[0] != "literal_%@test" {
		t.Fatalf("suggestions = %v", result.Emails)
	}
	if errors.Is(err, context.Canceled) {
		t.Fatal("unexpected context error")
	}
}
