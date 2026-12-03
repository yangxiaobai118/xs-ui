package service

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/config"
)

var routeCertName = regexp.MustCompile(`[^a-zA-Z0-9.-]+`)

// GenerateRouteCertificate creates a self-signed pair on disk for one route.
func (s *NginxService) GenerateRouteCertificate(domain string) (string, string, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return "", "", fmt.Errorf("domain is required")
	}
	certPEM, keyPEM, err := (&SingboxService{}).GenerateSelfSignedCertificate(domain)
	if err != nil {
		return "", "", err
	}
	dir := filepath.Join(filepath.Dir(config.GetDBPath()), "cert")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	name := routeCertName.ReplaceAllString(domain, "-")
	certPath := filepath.Join(dir, "route-"+name+".crt")
	keyPath := filepath.Join(dir, "route-"+name+".key")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o600); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(keyPath, []byte(keyPEM), 0o600); err != nil {
		return "", "", err
	}
	return certPath, keyPath, nil
}
