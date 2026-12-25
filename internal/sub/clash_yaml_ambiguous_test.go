package sub

import (
	"strings"
	"testing"
)

func TestClashYAMLQuotesAmbiguousStringsAndKeys(t *testing.T) {
	out, err := marshalClashYAML(map[string]any{
		"0b11":  "? key",
		"plain": map[string]any{"<<": "value", "0x10": "value"},
	})
	if err != nil {
		t.Fatalf("marshalClashYAML: %v", err)
	}
	text := string(out)
	for _, want := range []string{`"0b11"`, `'? key'`, `"<<"`, `"0x10"`} {
		if !strings.Contains(text, want) {
			t.Errorf("YAML %q lacks quoted %s", text, want)
		}
	}
}
