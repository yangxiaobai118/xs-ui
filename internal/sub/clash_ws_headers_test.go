package sub

import "testing"

func TestClashWSHeadersPreservesAllAndCanonicalisesHost(t *testing.T) {
	ws := map[string]any{
		"headers": map[string]any{
			"host":   []any{"edge.example.com"},
			"X-Test": "value",
			"X-List": []any{"first", "second"},
			"X-Int":  1,
		},
	}
	got := clashWSHeaders(ws)
	if got["Host"] != "edge.example.com" {
		t.Fatalf("Host = %v", got["Host"])
	}
	if _, ok := got["host"]; ok {
		t.Fatal("lowercase host must not be emitted")
	}
	if got["X-Test"] != "value" {
		t.Fatalf("X-Test = %v", got["X-Test"])
	}
	if got["X-List"] != "first" {
		t.Fatalf("X-List = %v", got["X-List"])
	}
	if _, ok := got["X-Int"]; ok {
		t.Fatal("non-string header must be skipped")
	}

	got = clashWSHeaders(map[string]any{"host": "explicit.example.com", "headers": map[string]any{"host": []any{"ignored.example.com"}}})
	if got["Host"] != "explicit.example.com" {
		t.Fatalf("explicit host = %v", got["Host"])
	}
}
