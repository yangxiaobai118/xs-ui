package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPromoteLegacyEnvCopiesLegacyValue(t *testing.T) {
	t.Setenv("XUI_LEGACY_PROBE", "legacy-value")
	t.Setenv("XSUI_LEGACY_PROBE", "")
	t.Cleanup(func() { _ = os.Unsetenv("XSUI_LEGACY_PROBE") })

	PromoteLegacyEnv()

	if got := os.Getenv("XSUI_LEGACY_PROBE"); got != "legacy-value" {
		t.Fatalf("XSUI_LEGACY_PROBE = %q, want the legacy value promoted", got)
	}
}

func TestPromoteLegacyEnvKeepsModernValue(t *testing.T) {
	t.Setenv("XUI_LEGACY_PROBE", "legacy-value")
	t.Setenv("XSUI_LEGACY_PROBE", "modern-value")

	PromoteLegacyEnv()

	if got := os.Getenv("XSUI_LEGACY_PROBE"); got != "modern-value" {
		t.Fatalf("XSUI_LEGACY_PROBE = %q, want the modern value kept", got)
	}
}

func TestGetDBPathFallsBackToLegacyFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XSUI_DB_FOLDER", dir)
	legacy := filepath.Join(dir, "x-ui.db")
	if err := os.WriteFile(legacy, []byte("legacy"), 0o644); err != nil {
		t.Fatalf("seed legacy db: %v", err)
	}

	if got := GetDBPath(); got != legacy {
		t.Fatalf("GetDBPath() = %q, want the pre-rename file %q", got, legacy)
	}
}

func TestPreferExistingDirPrefersModernWhenPresent(t *testing.T) {
	root := t.TempDir()
	modern := filepath.Join(root, "modern")
	legacy := filepath.Join(root, "legacy")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatalf("mkdir legacy: %v", err)
	}
	if got := preferExistingDir(modern, legacy); got != legacy {
		t.Fatalf("preferExistingDir = %q, want the legacy dir while modern is absent", got)
	}
	if err := os.MkdirAll(modern, 0o755); err != nil {
		t.Fatalf("mkdir modern: %v", err)
	}
	if got := preferExistingDir(modern, legacy); got != modern {
		t.Fatalf("preferExistingDir = %q, want the modern dir once it exists", got)
	}
}
