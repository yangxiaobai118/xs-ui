package sub

import (
	"maps"
	"strconv"
	"strings"
)

// clientFinalMask is an inbound's own finalmask as its clients run it: without the masks only a
// listener applies, and with the QUIC rates seen from the other end.
func clientFinalMask(finalmask map[string]any) map[string]any {
	dropServerOnlyFinalMasks(finalmask)
	quicParams, ok := finalmask["quicParams"].(map[string]any)
	if !ok {
		return finalmask
	}
	client := maps.Clone(finalmask)
	client["quicParams"] = dialerQuicParams(quicParams)
	return client
}

// dialerQuicParams trades the two Brutal rates: each end sends at its brutalUp and tells the other
// its brutalDown, so what a listener uploads is what its client downloads.
func dialerQuicParams(listener map[string]any) map[string]any {
	dialer := make(map[string]any, len(listener))
	congestionKey := ""
	for key, value := range listener {
		switch strings.ToLower(key) {
		case "brutalup":
			dialer["brutalDown"] = value
		case "brutaldown":
			dialer["brutalUp"] = value
		case "congestion":
			congestionKey = key
			dialer[key] = value
		default:
			dialer[key] = value
		}
	}
	// A listener may force its rate and cap nothing it receives; the core refuses a client like that.
	if congestion, _ := dialer[congestionKey].(string); strings.EqualFold(congestion, "force-brutal") && !isBrutalRate(dialer["brutalUp"]) {
		delete(dialer, congestionKey)
	}
	return dialer
}

// isBrutalRate reads a rate as xray-core's Bandwidth does: a number, then an optional unit.
func isBrutalRate(value any) bool {
	rate, _ := value.(string)
	rate = strings.TrimSpace(rate)
	if unit := strings.IndexFunc(rate, func(r rune) bool { return (r < '0' || r > '9') && r != '.' }); unit >= 0 {
		rate = rate[:unit]
	}
	number, err := strconv.ParseFloat(rate, 64)
	return err == nil && number > 0
}
