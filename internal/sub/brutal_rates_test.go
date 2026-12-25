package sub

import "testing"

func TestClientFinalMaskSwapsBrutalRates(t *testing.T) {
	fm := map[string]any{"quicParams": map[string]any{
		"congestion": "force-brutal", "brutalUp": "100 Mbps", "brutalDown": "50 Mbps",
	}}
	client := clientFinalMask(fm)
	quic, _ := client["quicParams"].(map[string]any)
	if quic["brutalUp"] != "50 Mbps" || quic["brutalDown"] != "100 Mbps" {
		t.Fatalf("client quicParams = %#v, want rates swapped", quic)
	}
	if quic["congestion"] != "force-brutal" {
		t.Fatalf("congestion = %#v, want force-brutal", quic["congestion"])
	}
}

func TestClientFinalMaskDropsUnusableForceBrutalClient(t *testing.T) {
	fm := map[string]any{"quicParams": map[string]any{
		"congestion": "force-brutal", "brutalUp": "10 Mbps", "brutalDown": "0",
	}}
	quic := clientFinalMask(fm)["quicParams"].(map[string]any)
	if _, ok := quic["congestion"]; ok {
		t.Fatalf("client congestion survived without a positive brutal rate: %#v", quic)
	}
}
