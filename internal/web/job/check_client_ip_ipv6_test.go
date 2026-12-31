package job

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func banLines(t *testing.T, entries ...model.ClientIpEntry) string {
	t.Helper()
	var out bytes.Buffer
	if err := writeBanLines(&out, "ipv6@example.test", entries); err != nil {
		t.Fatalf("writeBanLines: %v", err)
	}
	return out.String()
}

func TestBanLinesKeepBareIPv6ByDefault(t *testing.T) {
	t.Setenv("XSUI_IPLIMIT_IPV6_PREFIX", "")
	now := time.Now().Unix()
	out := banLines(t,
		model.ClientIpEntry{IP: "2001:db8:1:2::1", Timestamp: now},
		model.ClientIpEntry{IP: "203.0.113.9", Timestamp: now},
	)
	if !strings.Contains(out, "Disconnecting OLD IP = 2001:db8:1:2::1 ||") {
		t.Fatalf("bare IPv6 ban line missing:\n%s", out)
	}
	if !strings.Contains(out, "Disconnecting OLD IP = 203.0.113.9 ||") {
		t.Fatalf("IPv4 ban line missing:\n%s", out)
	}
	if strings.Contains(out, "2001:db8:1:2::1/") || strings.Contains(out, "::/64") {
		t.Fatalf("default prefix must not aggregate:\n%s", out)
	}
}

func TestBanLinesAggregateIPv6ToConfiguredPrefix(t *testing.T) {
	t.Setenv("XSUI_IPLIMIT_IPV6_PREFIX", "64")
	now := time.Now().Unix()
	out := banLines(t,
		model.ClientIpEntry{IP: "2001:db8:1:2::1", Timestamp: now},
		model.ClientIpEntry{IP: "2001:db8:1:2::ffff", Timestamp: now},
		model.ClientIpEntry{IP: "203.0.113.9", Timestamp: now},
		model.ClientIpEntry{IP: "::ffff:203.0.113.10", Timestamp: now},
	)
	if got := strings.Count(out, "Disconnecting OLD IP = 2001:db8:1:2::/64 ||"); got != 1 {
		t.Fatalf("aggregated /64 lines = %d, want 1 (duplicates removed):\n%s", got, out)
	}
	if strings.Contains(out, "::1 ||") || strings.Contains(out, "::ffff ||") {
		t.Fatalf("an address of the aggregated prefix leaked as its own line:\n%s", out)
	}
	if !strings.Contains(out, "Disconnecting OLD IP = 203.0.113.9 ||") {
		t.Fatalf("IPv4 ban line changed:\n%s", out)
	}
	if !strings.Contains(out, "Disconnecting OLD IP = 203.0.113.10 ||") {
		t.Fatalf("IPv4-mapped IPv6 address was aggregated or kept mapped:\n%s", out)
	}
}

func TestBanLinesIgnoreInvalidIPv6Prefix(t *testing.T) {
	for _, value := range []string{"abc", "0", "129", "64x", "-1"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("XSUI_IPLIMIT_IPV6_PREFIX", value)
			out := banLines(t, model.ClientIpEntry{IP: "2001:db8:1:2::1", Timestamp: 1})
			if !strings.Contains(out, "Disconnecting OLD IP = 2001:db8:1:2::1 ||") || strings.Contains(out, "::1/") {
				t.Fatalf("invalid prefix %q must fall back to a single address:\n%s", value, out)
			}
		})
	}
}
