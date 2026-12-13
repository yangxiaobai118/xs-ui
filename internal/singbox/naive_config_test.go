package singbox

import (
	"encoding/json"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestBuildConfigSkipsNaiveWithoutUsers(t *testing.T) {
	naive := &model.SingboxInbound{Tag: "naive", Protocol: "naive", Port: 443, Security: "tls", Enable: true}
	data, err := BuildConfig([]*model.SingboxInbound{naive}, nil, Options{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var cfg struct {
		Inbounds []map[string]any `json:"inbounds"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(cfg.Inbounds) != 0 {
		t.Fatalf("naive without users was rendered: %#v", cfg.Inbounds)
	}
}

func TestBuildConfigIncludesNaiveWithUsers(t *testing.T) {
	naive := &model.SingboxInbound{Tag: "naive", Protocol: "naive", Port: 443, Security: "tls", Enable: true}
	client := model.SingboxClient{Name: "alice", Password: "pw", Enable: true}
	data, err := BuildConfig([]*model.SingboxInbound{naive}, map[int][]model.SingboxClient{0: {client}}, Options{CertFile: "/tmp/cert.pem", KeyFile: "/tmp/key.pem"})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var cfg struct {
		Inbounds []struct {
			Type  string `json:"type"`
			Users []struct {
				Username string `json:"username"`
			} `json:"users"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(cfg.Inbounds) != 1 || cfg.Inbounds[0].Type != "naive" {
		t.Fatalf("inbounds = %#v", cfg.Inbounds)
	}
	if len(cfg.Inbounds[0].Users) != 1 || cfg.Inbounds[0].Users[0].Username != "alice" {
		t.Fatalf("users = %#v", cfg.Inbounds[0].Users)
	}
}
