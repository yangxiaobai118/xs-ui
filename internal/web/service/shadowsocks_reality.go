package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/common"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
)

// ShadowsocksRealityState is the one export-facing classification: ordinary
// Shadowsocks, valid protected Shadowsocks, or untrustworthy/ambiguous input.
type ShadowsocksRealityState int

const (
	ShadowsocksRealityOrdinary ShadowsocksRealityState = iota
	ShadowsocksRealityProtected
	ShadowsocksRealityInvalid
)

// ClassifyShadowsocksReality detects effective REALITY with core semantics and
// requires the canonical lowercase projection every export path understands.
func ClassifyShadowsocksReality(inbound *model.Inbound) (ShadowsocksRealityState, error) {
	return shadowsocksRealityProtection(inbound)
}

// validateShadowsocksReality keeps the opt-in combination to the one real-core
// path proven safe: RAW/TCP with the Shadowsocks listener restricted to TCP.
func validateShadowsocksReality(inbound *model.Inbound) error {
	_, err := shadowsocksRealityProtection(inbound)
	return err
}

func shadowsocksRealityProtection(inbound *model.Inbound) (ShadowsocksRealityState, error) {
	if inbound == nil || inbound.Protocol != model.Shadowsocks || inbound.StreamSettings == "" {
		return ShadowsocksRealityOrdinary, nil
	}
	stream, err := decodeUniqueTopLevelObject([]byte(inbound.StreamSettings), "network", "method", "security")
	if err != nil {
		return ShadowsocksRealityInvalid, shadowsocksRealityRejection("invalid Shadowsocks streamSettings: %v", err)
	}
	securityRaw, hasSecurity := stream["security"]
	if !hasSecurity || jsonNullValue(securityRaw) {
		return ShadowsocksRealityOrdinary, nil
	}
	security, err := jsonStringValue(securityRaw)
	if err != nil {
		return ShadowsocksRealityInvalid, shadowsocksRealityRejection("invalid Shadowsocks streamSettings security: %v", err)
	}
	// xray-core lowercases security but does not trim it; match that exactly.
	switch strings.ToLower(security) {
	case "", "none", "tls":
		return ShadowsocksRealityOrdinary, nil
	case "reality":
	default:
		return ShadowsocksRealityInvalid, shadowsocksRealityRejection("unknown Shadowsocks streamSettings security %q", security)
	}
	if err := canonicalShadowsocksReality([]byte(inbound.StreamSettings)); err != nil {
		return ShadowsocksRealityInvalid, err
	}
	// StreamConfig.Build gives Method precedence over Network; null means absent.
	transportRaw, hasTransport := stream["method"]
	if !hasTransport || jsonNullValue(transportRaw) {
		transportRaw, hasTransport = stream["network"]
		if !hasTransport || jsonNullValue(transportRaw) {
			hasTransport = false
		}
	}
	if hasTransport {
		transport, err := jsonStringValue(transportRaw)
		if err != nil || !common.IsTCPTransport(transport) {
			return ShadowsocksRealityInvalid, shadowsocksRealityRejection("Shadowsocks REALITY requires the RAW/TCP transport")
		}
	}
	settings, err := decodeUniqueTopLevelObject([]byte(inbound.Settings), "network")
	if err != nil {
		return ShadowsocksRealityInvalid, shadowsocksRealityRejection("invalid Shadowsocks settings: %v", err)
	}
	networkRaw, ok := settings["network"]
	if !ok || jsonNullValue(networkRaw) {
		// NetworkList.Build defaults a nil list to TCP; absent/null is safe.
		return ShadowsocksRealityProtected, nil
	}
	network, err := jsonStringValue(networkRaw)
	if err != nil || !strings.EqualFold(network, "tcp") {
		return ShadowsocksRealityInvalid, shadowsocksRealityRejection(`Shadowsocks REALITY requires settings.network="tcp"; native UDP is not protected by REALITY`)
	}
	return ShadowsocksRealityProtected, nil
}

// canonicalShadowsocksReality rejects protected streams that exports cannot
// project safely: alias keys/values or anything but one REALITY object.
func canonicalShadowsocksReality(streamSettings []byte) error {
	values, err := scanTopLevelValues(streamSettings, "security", "realitySettings")
	if err != nil {
		return shadowsocksRealityRejection("invalid Shadowsocks streamSettings: %v", err)
	}
	security, ok := values["security"]
	if !ok || security.key != "security" {
		return shadowsocksRealityRejection(`Shadowsocks REALITY requires the lowercase "security" field`)
	}
	value, err := jsonStringValue(security.value)
	if err != nil || value != "reality" {
		return shadowsocksRealityRejection(`Shadowsocks REALITY requires "security":"reality" (lowercase)`)
	}
	block, ok := values["realitySettings"]
	if !ok || block.key != "realitySettings" {
		return shadowsocksRealityRejection(`Shadowsocks REALITY requires a lowercase "realitySettings" object`)
	}
	var object map[string]json.RawMessage
	if jsonNullValue(block.value) || json.Unmarshal(block.value, &object) != nil || object == nil {
		return shadowsocksRealityRejection(`Shadowsocks REALITY requires a non-null "realitySettings" object`)
	}
	return nil
}

func shadowsocksRealityRejection(format string, args ...any) error {
	return wirecodec.WithInboundConfigRejection(common.NewErrorf(format, args...), wirecodec.InboundValidationFailed)
}

func jsonNullValue(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// topLevelValue keeps the original key spelling so protected configs can
// require the canonical lowercase form every export path understands.
type topLevelValue struct {
	key   string
	value json.RawMessage
}

// decodeUniqueTopLevelObject rejects duplicate watched keys so a last-wins
// decode cannot wash out an unsafe value. Only watched keys are returned.
func decodeUniqueTopLevelObject(raw []byte, watched ...string) (map[string]json.RawMessage, error) {
	values, err := scanTopLevelValues(raw, watched...)
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		out[key] = value.value
	}
	return out, nil
}

func scanTopLevelValues(raw []byte, watched ...string) (map[string]topLevelValue, error) {
	if !json.Valid(raw) {
		return nil, errors.New("invalid JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, errors.New("not a JSON object")
	}
	out := make(map[string]topLevelValue, len(watched))
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, errors.New("invalid object key")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		canonical, ok := watchedField(watched, key)
		if !ok {
			continue
		}
		if _, exists := out[canonical]; exists {
			return nil, fmt.Errorf("ambiguous duplicate %q", key)
		}
		out[canonical] = topLevelValue{key: key, value: value}
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data")
	}
	return out, nil
}

// watchedField matches like encoding/json field lookup (Unicode case folding)
// while keeping the caller's canonical spelling as the result key.
func watchedField(watched []string, key string) (string, bool) {
	for _, field := range watched {
		if strings.EqualFold(field, key) {
			return field, true
		}
	}
	return "", false
}

func jsonStringValue(raw json.RawMessage) (string, error) {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	return value, nil
}
