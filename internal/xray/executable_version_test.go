package xray

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseVersionOutput(t *testing.T) {
	for _, tc := range []struct {
		name, output, want string
	}{
		{"first line", "Xray 26.6.27 (Xray, Penetrates Everything.) Custom\nA unified platform.", "26.6.27"},
		{"case-insensitive", "xray 1.2.3", "1.2.3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseVersionOutput([]byte(tc.output))
			if err != nil || got != tc.want {
				t.Fatalf("parseVersionOutput(%q) = %q, %v; want %q", tc.output, got, err, tc.want)
			}
		})
	}
	for _, bad := range []string{"", "garbage", "Xray"} {
		if _, err := parseVersionOutput([]byte(bad)); !errors.Is(err, ErrUnrecognizedVersionOutput) {
			t.Errorf("parseVersionOutput(%q) error = %v, want ErrUnrecognizedVersionOutput", bad, err)
		}
	}
}

func TestExecutableSnapshotDetectsReplacement(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "xray")
	if err := os.WriteFile(binary, []byte("one"), 0o755); err != nil {
		t.Fatal(err)
	}
	snapshot, err := SnapshotExecutable(binary)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.MatchesCurrent() {
		t.Fatal("a fresh snapshot does not match its file")
	}
	if err := os.WriteFile(binary, []byte("a longer replacement"), 0o755); err != nil {
		t.Fatal(err)
	}
	if snapshot.MatchesCurrent() {
		t.Fatal("the snapshot matched after the binary was replaced")
	}
	if _, err := SnapshotExecutable(dir); !errors.Is(err, ErrExecutableNotRegular) {
		t.Fatalf("directory snapshot error = %v, want ErrExecutableNotRegular", err)
	}
}
