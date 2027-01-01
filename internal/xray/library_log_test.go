package xray

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	corelog "github.com/xtls/xray-core/common/log"

	"github.com/yangxiaobai118/xs-ui/v3/internal/logger"
)

type recordingLogSink struct {
	mu    sync.Mutex
	lines []string
}

func (s *recordingLogSink) level(name string) func(...any) {
	return func(args ...any) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.lines = append(s.lines, name+":"+fmt.Sprint(args...))
	}
}

func (s *recordingLogSink) snapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.lines...)
}

func newTestLibraryHandler(sink *recordingLogSink, now func() time.Time) *LibraryLogHandler {
	return &LibraryLogHandler{
		coalescer: logger.NewWarningCoalescer(),
		now:       now,
		sink: libraryLogSink{
			debug:   sink.level("debug"),
			info:    sink.level("info"),
			warning: sink.level("warn"),
			error:   sink.level("error"),
		},
	}
}

func TestLibraryLogHandlerCoalescesRepeatedWarnings(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	sink := &recordingLogSink{}
	handler := newTestLibraryHandler(sink, func() time.Time { return now })
	msg := &corelog.GeneralMessage{Severity: corelog.Severity_Warning, Content: "duplicate warning"}

	for range 5 {
		handler.Handle(msg)
	}
	lines := sink.snapshot()
	if len(lines) != 1 || lines[0] != "warn:duplicate warning" {
		t.Fatalf("first burst = %q, want one warning", lines)
	}

	now = now.Add(10 * time.Minute)
	handler.Handle(msg)
	lines = sink.snapshot()
	if len(lines) != 2 || !strings.Contains(lines[1], "(suppressed 4 repeats)") {
		t.Fatalf("summary = %q, want the suppressed repeat count", lines)
	}
}

func TestLibraryLogHandlerRoutesBySeverityAndDropsTrafficLogs(t *testing.T) {
	sink := &recordingLogSink{}
	handler := newTestLibraryHandler(sink, time.Now)
	handler.Handle(&corelog.GeneralMessage{Severity: corelog.Severity_Error, Content: "boom"})
	handler.Handle(&corelog.GeneralMessage{Severity: corelog.Severity_Info, Content: "hello"})
	handler.Handle(&corelog.GeneralMessage{Severity: corelog.Severity_Debug, Content: "detail"})
	handler.Handle(&corelog.AccessMessage{})
	handler.Handle(&corelog.DNSLog{})

	lines := sink.snapshot()
	want := []string{"error:boom", "info:hello", "debug:detail"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
}
