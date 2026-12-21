package link

import "testing"

func TestParseLinkRawTransportNormalizedToTCP(t *testing.T) {
	res, err := ParseLink("vless://11111111-2222-4333-8444-555555555555@1.2.3.4:443?type=raw&security=reality&sni=www.example.com&fp=chrome&pbk=Cna69m9QqXyd0kdZkMzl5UNZeR69nBmGiVoyEapi5Cw&sid=ede249c7&flow=xtls-rprx-vision#raw")
	if err != nil {
		t.Fatalf("ParseLink(raw) failed: %v", err)
	}
	stream, _ := res.Outbound["streamSettings"].(map[string]any)
	if stream == nil {
		t.Fatal("no stream settings")
	}
	if stream["network"] != "tcp" {
		t.Fatalf("network = %v, want tcp", stream["network"])
	}
}
