package service

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/config"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// setupCertificateDB gives the test a temp DB folder, which is also where
// acme.sh keeps its state for the panel.
func setupCertificateDB(t *testing.T) string {
	t.Helper()
	setupConflictDB(t)
	return config.GetDBFolderPath()
}

func acmeCertDir(dbDir, name string) string {
	return filepath.Join(dbDir, ".acme.sh", name+"_ecc")
}

// writeAcmeCertificate writes a leaf certificate and its key, the layout
// acme.sh leaves behind: fullchain.cer plus <name>.key.
func writeAcmeCertificate(t *testing.T, dir, keyName string, dnsNames ...string) (string, string) {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dnsNames[0]},
		DNSNames:     dnsNames,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(private)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create certificate dir: %v", err)
	}
	certFile := filepath.Join(dir, "fullchain.cer")
	keyFile := filepath.Join(dir, keyName+".key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("write certificate: %v", err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return certFile, keyFile
}

func TestPreferredCertificateUsesAcmeOutput(t *testing.T) {
	dbDir := setupCertificateDB(t)
	certFile, keyFile := writeAcmeCertificate(t, acmeCertDir(dbDir, "panel.example.com"), "panel.example.com", "panel.example.com")

	pair, ok := PreferredCertificate("panel.example.com")
	if !ok {
		t.Fatal("PreferredCertificate found no pair, want the certificate acme.sh issued")
	}
	if pair.CertFile != certFile || pair.KeyFile != keyFile {
		t.Fatalf("PreferredCertificate = %s + %s, want %s + %s", pair.CertFile, pair.KeyFile, certFile, keyFile)
	}
}

func TestPreferredCertificateMatchesDomainBeforeRecency(t *testing.T) {
	dbDir := setupCertificateDB(t)
	otherCert, _ := writeAcmeCertificate(t, acmeCertDir(dbDir, "other.example.com"), "other.example.com", "other.example.com")
	wildcardCert, _ := writeAcmeCertificate(t, acmeCertDir(dbDir, "wildcard"), "wildcard", "*.example.com")
	// The wildcard is the older renewal; a newest-first pick would hand out the
	// cert for another host and every browser would reject the panel.
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(wildcardCert, old, old); err != nil {
		t.Fatalf("age wildcard certificate: %v", err)
	}
	if err := os.Chtimes(otherCert, time.Now(), time.Now()); err != nil {
		t.Fatalf("touch other certificate: %v", err)
	}

	pair, ok := PreferredCertificate("panel.example.com")
	if !ok {
		t.Fatal("PreferredCertificate found no pair")
	}
	if pair.CertFile != wildcardCert {
		t.Fatalf("PreferredCertificate picked %s, want the wildcard certificate %s", pair.CertFile, wildcardCert)
	}
}

func TestDiscoverCertificatePairsSkipsKeylessCert(t *testing.T) {
	dbDir := setupCertificateDB(t)
	dir := acmeCertDir(dbDir, "broken.example.com")
	certFile, keyFile := writeAcmeCertificate(t, dir, "broken.example.com", "broken.example.com")
	if err := os.Remove(keyFile); err != nil {
		t.Fatalf("remove key: %v", err)
	}

	if _, ok := PreferredCertificate(); ok {
		t.Fatalf("%s has no key, so it must not be offered to a TLS consumer", certFile)
	}
}

func TestGetFrontCertificate(t *testing.T) {
	t.Run("empty front inherits the discovered pair", func(t *testing.T) {
		dbDir := setupCertificateDB(t)
		certFile, keyFile := writeAcmeCertificate(t, acmeCertDir(dbDir, "panel.example.com"), "panel.example.com", "panel.example.com")
		front := model.NginxFront{Id: 1, Mode: "stream", PanelDomain: "panel.example.com"}
		if err := database.GetDB().Create(&front).Error; err != nil {
			t.Fatalf("create front: %v", err)
		}

		loaded, err := (&NginxService{}).GetFront()
		if err != nil {
			t.Fatalf("GetFront: %v", err)
		}
		if loaded.CertFile != certFile || loaded.KeyFile != keyFile {
			t.Fatalf("GetFront cert = %s + %s, want the discovered pair %s + %s", loaded.CertFile, loaded.KeyFile, certFile, keyFile)
		}
	})

	t.Run("configured pair wins over discovery", func(t *testing.T) {
		dbDir := setupCertificateDB(t)
		writeAcmeCertificate(t, acmeCertDir(dbDir, "panel.example.com"), "panel.example.com", "panel.example.com")
		front := model.NginxFront{
			Id:          1,
			Mode:        "stream",
			PanelDomain: "panel.example.com",
			CertFile:    "/etc/ssl/panel.crt",
			KeyFile:     "/etc/ssl/panel.key",
		}
		if err := database.GetDB().Create(&front).Error; err != nil {
			t.Fatalf("create front: %v", err)
		}

		loaded, err := (&NginxService{}).GetFront()
		if err != nil {
			t.Fatalf("GetFront: %v", err)
		}
		if loaded.CertFile != "/etc/ssl/panel.crt" || loaded.KeyFile != "/etc/ssl/panel.key" {
			t.Fatalf("GetFront cert = %s + %s, want the configured pair", loaded.CertFile, loaded.KeyFile)
		}
	})
}
