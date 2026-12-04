package service

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// CertificatePair is a certificate and the private key that matches it.
type CertificatePair struct {
	CertFile string
	KeyFile  string
}

// DiscoverCertificatePairs lists the pairs this host can serve, most
// authoritative first: panel certificate, acme.sh output, then configured sites.
func DiscoverCertificatePairs() []CertificatePair {
	pairs := make([]CertificatePair, 0, 8)
	seen := map[string]bool{}
	add := func(pair CertificatePair, needFiles bool) {
		certFile := strings.TrimSpace(pair.CertFile)
		keyFile := strings.TrimSpace(pair.KeyFile)
		if certFile == "" || keyFile == "" {
			return
		}
		if needFiles && !pairOnDisk(certFile, keyFile) {
			return
		}
		id := certFile + "\x00" + keyFile
		if seen[id] {
			return
		}
		seen[id] = true
		pairs = append(pairs, CertificatePair{CertFile: certFile, KeyFile: keyFile})
	}

	// The panel setting is explicit configuration; an issuer outside the panel
	// may fill those paths later, so they are trusted as given.
	setting := &SettingService{}
	certFile, certErr := setting.GetCertFile()
	keyFile, keyErr := setting.GetKeyFile()
	if certErr == nil && keyErr == nil {
		add(CertificatePair{CertFile: certFile, KeyFile: keyFile}, false)
	}
	for _, pair := range acmeCertificatePairs() {
		add(pair, false)
	}
	for _, pair := range routeCertificatePairs() {
		add(pair, true)
	}
	for _, pair := range singboxCertificatePairs() {
		add(pair, true)
	}
	for _, pair := range xrayCertificatePairs() {
		add(pair, true)
	}
	return pairs
}

// PreferredCertificate returns the pair a TLS consumer should point at: the
// first pair whose certificate covers one of the domains, else the best pair.
func PreferredCertificate(domains ...string) (CertificatePair, bool) {
	pairs := DiscoverCertificatePairs()
	if len(pairs) == 0 {
		return CertificatePair{}, false
	}
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain == "" {
			continue
		}
		for _, pair := range pairs {
			if certificateCoversDomain(pair.CertFile, domain) {
				return pair, true
			}
		}
	}
	return pairs[0], true
}

// acmeCertificatePairs reads the certificates acme.sh renews in place, newest
// first, so a renewed certificate wins over an older one.
func acmeCertificatePairs() []CertificatePair {
	type candidate struct {
		pair       CertificatePair
		modTime    time.Time
		certFileNm string
	}
	var candidates []candidate
	for _, root := range []string{filepath.Join(acmeHome(), ".acme.sh"), "/.acme.sh"} {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(root, entry.Name())
			certFile := filepath.Join(dir, "fullchain.cer")
			info, err := os.Stat(certFile)
			if err != nil {
				continue
			}
			keyFile := filepath.Join(dir, strings.TrimSuffix(entry.Name(), "_ecc")+".key")
			if _, err := os.Stat(keyFile); err != nil {
				keyFile = firstKeyInDir(dir)
			}
			if keyFile == "" {
				continue
			}
			candidates = append(candidates, candidate{
				pair:       CertificatePair{CertFile: certFile, KeyFile: keyFile},
				modTime:    info.ModTime(),
				certFileNm: certFile,
			})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].modTime.Equal(candidates[j].modTime) {
			return candidates[i].certFileNm < candidates[j].certFileNm
		}
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	pairs := make([]CertificatePair, 0, len(candidates))
	for _, candidate := range candidates {
		pairs = append(pairs, candidate.pair)
	}
	return pairs
}

// routeCertificatePairs reads the per-site certificates of nginx routes.
func routeCertificatePairs() []CertificatePair {
	var routes []model.NginxRoute
	if err := database.GetDB().Order("domain ASC").Find(&routes).Error; err != nil {
		return nil
	}
	pairs := make([]CertificatePair, 0, len(routes))
	for _, route := range routes {
		if route.CertFile == "" || route.KeyFile == "" {
			continue
		}
		pairs = append(pairs, CertificatePair{CertFile: route.CertFile, KeyFile: route.KeyFile})
	}
	return pairs
}

// singboxCertificatePairs reads the certificate each sing-box inbound serves.
func singboxCertificatePairs() []CertificatePair {
	var inbounds []model.SingboxInbound
	if err := database.GetDB().Order("tag ASC").Find(&inbounds).Error; err != nil {
		return nil
	}
	pairs := make([]CertificatePair, 0, len(inbounds))
	for _, inbound := range inbounds {
		if inbound.CertFile == "" || inbound.KeyFile == "" {
			continue
		}
		pairs = append(pairs, CertificatePair{CertFile: inbound.CertFile, KeyFile: inbound.KeyFile})
	}
	return pairs
}

// xrayCertificatePairs reads the certificate each affected xray inbound serves.
func xrayCertificatePairs() []CertificatePair {
	var inbounds []model.Inbound
	if err := database.GetDB().Order("id ASC").Find(&inbounds).Error; err != nil {
		return nil
	}
	pairs := make([]CertificatePair, 0, len(inbounds))
	for _, inbound := range inbounds {
		var payload struct {
			TLSSettings struct {
				Certificates []struct {
					CertificateFile string `json:"certificateFile"`
					KeyFile         string `json:"keyFile"`
				} `json:"certificates"`
			} `json:"tlsSettings"`
		}
		if json.Unmarshal([]byte(inbound.StreamSettings), &payload) != nil {
			continue
		}
		if len(payload.TLSSettings.Certificates) == 0 {
			continue
		}
		first := payload.TLSSettings.Certificates[0]
		if first.CertificateFile == "" || first.KeyFile == "" {
			continue
		}
		pairs = append(pairs, CertificatePair{CertFile: first.CertificateFile, KeyFile: first.KeyFile})
	}
	return pairs
}

func pairOnDisk(certFile, keyFile string) bool {
	if _, err := os.Stat(certFile); err != nil {
		return false
	}
	if _, err := os.Stat(keyFile); err != nil {
		return false
	}
	return true
}

// firstKeyInDir picks the single private key acme.sh keeps beside a cert.
func firstKeyInDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".key") {
			continue
		}
		return filepath.Join(dir, entry.Name())
	}
	return ""
}

func certificateCoversDomain(certFile, domain string) bool {
	parsed := parseCertificate(certFile)
	if parsed == nil {
		return false
	}
	if hostnameMatches(parsed.Subject.CommonName, domain) {
		return true
	}
	for _, name := range parsed.DNSNames {
		if hostnameMatches(name, domain) {
			return true
		}
	}
	return false
}

// parseCertificate reads the leaf certificate of a PEM file, chain included.
func parseCertificate(certFile string) *x509.Certificate {
	encoded, err := os.ReadFile(certFile)
	if err != nil {
		return nil
	}
	for {
		block, rest := pem.Decode(encoded)
		if block == nil {
			return nil
		}
		if block.Type == "CERTIFICATE" {
			parsed, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return nil
			}
			return parsed
		}
		encoded = rest
	}
}

// hostnameMatches accepts one SAN or CN name, wildcard included.
func hostnameMatches(pattern, host string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return false
	}
	if !strings.HasPrefix(pattern, "*.") {
		return pattern == host
	}
	suffix := pattern[1:]
	if !strings.HasSuffix(host, suffix) || len(host) <= len(suffix) {
		return false
	}
	return !strings.Contains(strings.TrimSuffix(host, suffix), ".")
}
