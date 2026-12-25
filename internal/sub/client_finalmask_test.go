package sub

import "testing"

func TestClientFinalMaskDropsProxyProtocolButKeepsTurn(t *testing.T) {
	fm := map[string]any{
		"tcp": []any{
			map[string]any{"type": "fragment", "settings": map[string]any{}},
			map[string]any{"type": "proxy-protocol", "settings": map[string]any{"version": 2}},
		},
		"udp": []any{
			map[string]any{"type": "turn", "settings": map[string]any{}},
		},
	}
	client := clientFinalMask(fm)
	tcp, _ := client["tcp"].([]any)
	if len(tcp) != 1 {
		t.Fatalf("client tcp masks = %v, want only fragment", tcp)
	}
	if got := tcp[0].(map[string]any)["type"]; got != "fragment" {
		t.Fatalf("client tcp mask type = %v, want fragment", got)
	}
	udp, _ := client["udp"].([]any)
	if len(udp) != 1 || udp[0].(map[string]any)["type"] != "turn" {
		t.Fatalf("client udp masks = %v, want turn kept", udp)
	}
}
