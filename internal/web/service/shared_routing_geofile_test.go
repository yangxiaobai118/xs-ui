package service

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMissingSharedRoutingGeofiles(t *testing.T) {
	dir := testTempDir(t)
	t.Setenv("XRAY_LOCATION_ASSET", dir)
	rules := []map[string]any{
		{"domain": []any{"geosite:category-ads-all"}},
		{"ip": []any{"geoip:cn"}},
		{"ip": []any{"ext:geoip_IR.dat:ir"}},
		{"domain": []any{"plain.example"}},
	}
	want := []string{"geoip.dat", "geoip_IR.dat", "geosite.dat"}
	if got := missingSharedRoutingGeofiles(rules); !slices.Equal(got, want) {
		t.Fatalf("missing files = %v, want %v", got, want)
	}
	for _, name := range []string{"geoip.dat", "geosite.dat"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("test"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if got, want := missingSharedRoutingGeofiles(rules), []string{"geoip_IR.dat"}; !slices.Equal(got, want) {
		t.Fatalf("missing files after two downloads = %v, want %v", got, want)
	}
}
