package service

import (
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestValidateInboundBuildInputRejectsBadH2Params(t *testing.T) {
	inbound := &model.Inbound{
		Protocol:       model.VLESS,
		StreamSettings: `{"network":"xhttp","xhttpSettings":{"h2Params":{"maxConcurrentStreams":"bad"}}}`,
	}
	if err := validateInboundBuildInput(inbound); err == nil {
		t.Fatal("invalid xhttp h2Params was accepted")
	}
}
