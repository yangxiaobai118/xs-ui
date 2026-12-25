package xray

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/xtls/xray-core/infra/conf"
)

// ValidateRoutingConfig runs the same RouterConfig.Build the core startup path
// uses, so a syntactically valid but unbuildable rule is refused at save time.
func ValidateRoutingConfig(raw []byte) error {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	ensureXrayAssetLocation()
	var routerConf conf.RouterConfig
	if err := json.Unmarshal(raw, &routerConf); err != nil {
		return fmt.Errorf("routing: %w", err)
	}
	if _, err := routerConf.Build(); err != nil {
		return fmt.Errorf("routing: %w", err)
	}
	return nil
}

// ValidateDNSConfig runs DNSConfig.Build so script conflicts and invalid server
// settings are refused before the template can reach a running core.
func ValidateDNSConfig(raw []byte) error {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	ensureXrayAssetLocation()
	var dnsConf conf.DNSConfig
	if err := json.Unmarshal(raw, &dnsConf); err != nil {
		return fmt.Errorf("dns: %w", err)
	}
	if _, err := dnsConf.Build(); err != nil {
		return fmt.Errorf("dns: %w", err)
	}
	return nil
}
