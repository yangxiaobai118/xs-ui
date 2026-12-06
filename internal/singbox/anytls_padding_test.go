package singbox

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestAnyTLSPaddingSchemeModes(t *testing.T) {
	if got := anytlsPaddingScheme(&model.SingboxInbound{Protocol: "anytls"}); got != nil {
		t.Fatalf("default scheme = %v, want nil (core default)", got)
	}
	random := anytlsPaddingScheme(&model.SingboxInbound{Protocol: "anytls", PaddingMode: "random"})
	if len(random) != 8 || random[0] != "stop=8" {
		t.Fatalf("random scheme = %v", random)
	}
	custom := anytlsPaddingScheme(&model.SingboxInbound{Protocol: "anytls", PaddingMode: "custom", PaddingScheme: `["stop=8","0=30-30"]`})
	if len(custom) != 2 || custom[1] != "0=30-30" {
		t.Fatalf("custom scheme = %v", custom)
	}
}

func TestAnyTLSCustomPaddingRejectsInvalidJSON(t *testing.T) {
	in := &model.SingboxInbound{Protocol: "anytls", Tag: "a", Port: 443, Security: "tls", Network: "tcp", PaddingMode: "custom", PaddingScheme: "not-json"}
	err := ValidateInbound(in)
	if err == nil || !strings.Contains(err.Error(), "padding scheme") {
		t.Fatalf("invalid custom padding error = %v", err)
	}
}
