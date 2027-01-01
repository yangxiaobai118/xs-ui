package service

import (
	"encoding/json"
	"testing"
)

// Client lists put the row number in "id"; sending an edited row back must not replace
// the client's own UUID id with it.
func TestClientPayloadWithHwidIgnoresNumericRowID(t *testing.T) {
	var row clientPayloadWithHwid
	if err := json.Unmarshal([]byte(`{"id":7,"email":"alice@example.test","limitHwid":3}`), &row); err != nil {
		t.Fatalf("unmarshal row number: %v", err)
	}
	if row.ID != "" || row.Email != "alice@example.test" || row.LimitHwid != 3 {
		t.Fatalf("row = %+v, want the numeric id ignored and the rest kept", row)
	}

	if err := json.Unmarshal([]byte(`{"id":"11111111-2222-4333-8444-555555555555","email":"alice@example.test"}`), &row); err != nil {
		t.Fatalf("unmarshal UUID id: %v", err)
	}
	if row.ID != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("ID = %q, want the string id kept", row.ID)
	}
}
