package service

import (
	"strings"
	"testing"
)

func TestSaveXraySettingRejectsUnbuildableRoutingAndDNS(t *testing.T) {
	setupSettingTestDB(t)
	svc := &XraySettingService{}
	outbound := `"outbounds":[{"tag":"direct","protocol":"freedom","settings":{}}]`
	base := `{` + outbound + `}`
	if err := svc.SaveXraySetting(base); err != nil {
		t.Fatalf("seed valid template: %v", err)
	}
	before, err := svc.getSetting("xrayTemplateConfig")
	if err != nil {
		t.Fatalf("read seeded template: %v", err)
	}

	cases := []struct {
		name     string
		template string
		want     string
	}{
		{
			name:     "unknown balancer strategy",
			template: `{` + outbound + `,"routing":{"balancers":[{"tag":"b","selector":["direct"],"strategy":{"type":"no-such"}}]}}`,
			want:     "unknown balancing strategy",
		},
		{
			name:     "DNS server with an invalid expected IP",
			template: `{` + outbound + `,"dns":{"servers":[{"address":"1.1.1.1","expectedIPs":["not-an-ip"]}]}}`,
			want:     "illegal ip rule",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.SaveXraySetting(tc.template)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("SaveXraySetting = %v, want error containing %q", err, tc.want)
			}
			after, getErr := svc.getSetting("xrayTemplateConfig")
			if getErr != nil {
				t.Fatalf("read stored template: %v", getErr)
			}
			if after.Value != before.Value {
				t.Fatalf("rejected save changed stored template from %q to %q", before.Value, after.Value)
			}
		})
	}
}

func TestSaveXraySettingKeepsLegacyUnbuildableRoutingOnUnrelatedEdit(t *testing.T) {
	setupSettingTestDB(t)
	svc := &XraySettingService{}
	outbound := `"outbounds":[{"tag":"direct","protocol":"freedom","settings":{}}]`
	legacy := `{"log":{"loglevel":"warning"},` + outbound + `,"routing":{"balancers":[{"tag":"b","selector":["direct"],"strategy":{"type":"no-such"}}]}}`
	if err := svc.saveSetting("xrayTemplateConfig", legacy); err != nil {
		t.Fatalf("seed legacy template: %v", err)
	}

	changed := `{"log":{"loglevel":"debug"},` + outbound + `,"routing":{"balancers":[{"tag":"b","selector":["direct"],"strategy":{"type":"no-such"}}]}}`
	if err := svc.SaveXraySetting(changed); err != nil {
		t.Fatalf("unchanged legacy routing blocked unrelated save: %v", err)
	}
}
