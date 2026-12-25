package database

import (
	"encoding/json"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSeedersRemoveStoredRoutingScript(t *testing.T) {
	initMigrateDB(t)
	seedTemplate(t, `{"routing":{"domainStrategy":"AsIs","script":"route.lua","rules":[{"type":"field","inboundTag":["api"],"outboundTag":"api"}]},"dns":{"script":"dns.lua"}}`)
	if err := GetDB().Where("seeder_name = ?", "RoutingScriptRemoved").Delete(&model.HistoryOfSeeders{}).Error; err != nil {
		t.Fatalf("clear seeder history: %v", err)
	}
	if err := runSeeders(false); err != nil {
		t.Fatalf("runSeeders: %v", err)
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(storedTemplate(t)), &got); err != nil {
		t.Fatalf("stored template: %v", err)
	}
	if err := json.Unmarshal([]byte(`{"routing":{"domainStrategy":"AsIs","rules":[{"type":"field","inboundTag":["api"],"outboundTag":"api"}]},"dns":{"script":"dns.lua"}}`), &want); err != nil {
		t.Fatal(err)
	}
	if got != nil && want != nil && !jsonEqual(got, want) {
		t.Fatalf("stored template = %v, want %v", got, want)
	}
}

func jsonEqual(a, b map[string]any) bool {
	av, _ := json.Marshal(a)
	bv, _ := json.Marshal(b)
	return string(av) == string(bv)
}
