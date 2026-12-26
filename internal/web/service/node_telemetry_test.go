package service

import (
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestNodeTelemetryIsExposedOnlyWhileFresh(t *testing.T) {
	now := time.Now()
	cpu := 12.5
	sample := &model.NodeTelemetry{SampledAt: now.UnixMilli(), CpuPct: &cpu}
	node := &model.Node{Id: 1, Name: "telemetry-node", Enable: true, Status: "online", Telemetry: sample}
	view := toNodeView(node)
	if view == nil || view.Telemetry == nil || view.Telemetry.CpuPct == nil || *view.Telemetry.CpuPct != cpu {
		t.Fatalf("node view telemetry = %+v", view)
	}
	if view.Telemetry.SampleAgeMillis == nil || *view.Telemetry.SampleAgeMillis < 0 {
		t.Fatalf("sample age = %+v", view.Telemetry.SampleAgeMillis)
	}
	sample.SampledAt = now.Add(-nodeTelemetryFreshness - time.Second).UnixMilli()
	if view := toNodeView(node); view == nil || view.Telemetry != nil {
		t.Fatalf("stale telemetry was exposed: %+v", view)
	}
	node.Status = "offline"
	sample.SampledAt = now.UnixMilli()
	if view := toNodeView(node); view == nil || view.Telemetry != nil {
		t.Fatalf("offline telemetry was exposed: %+v", view)
	}
}
