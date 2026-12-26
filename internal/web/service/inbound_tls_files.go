package service

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func validateInboundTLSCertificateFiles(streamSettings string) error {
	if strings.TrimSpace(streamSettings) == "" {
		return nil
	}
	var stream struct {
		Security    string          `json:"security"`
		TLSSettings json.RawMessage `json:"tlsSettings"`
	}
	if err := json.Unmarshal([]byte(streamSettings), &stream); err != nil || !strings.EqualFold(stream.Security, "tls") {
		return nil
	}
	var settings struct {
		Certificates []struct {
			CertificateFile string `json:"certificateFile"`
			KeyFile         string `json:"keyFile"`
		} `json:"certificates"`
	}
	if len(stream.TLSSettings) > 0 {
		if err := json.Unmarshal(stream.TLSSettings, &settings); err != nil {
			return nil
		}
	}
	for i, cert := range settings.Certificates {
		if err := checkInboundTLSFile(cert.CertificateFile); err != nil {
			return fmt.Errorf("TLS certificate %d certificateFile: file is missing on this host: %w", i+1, err)
		}
		if err := checkInboundTLSFile(cert.KeyFile); err != nil {
			return fmt.Errorf("TLS certificate %d keyFile: file is missing on this host: %w", i+1, err)
		}
	}
	return nil
}

func checkInboundTLSFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file")
	}
	return nil
}
