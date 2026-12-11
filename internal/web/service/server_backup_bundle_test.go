package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

func buildTestBundle(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(content))}); err != nil {
			t.Fatalf("write header: %v", err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("write body: %v", err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return buf.Bytes()
}

func TestUnpackBackupBundle(t *testing.T) {
	bundle := buildTestBundle(t, map[string]string{
		"manifest.json":       `{"version":"1.0.57"}`,
		"database/xs-ui.db":   "sqlite-bytes",
		"singbox/config.json": `{"log":{}}`,
		"nginx/http.conf":     "# http",
		"nginx/stream.conf":   "# stream",
	})
	db, configs, err := unpackBackupBundle(bundle)
	if err != nil {
		t.Fatalf("unpack: %v", err)
	}
	if string(db) != "sqlite-bytes" {
		t.Fatalf("db = %q", db)
	}
	if len(configs) != 3 || string(configs["nginx/http.conf"]) != "# http" {
		t.Fatalf("configs = %#v", configs)
	}
}

func TestUnpackBackupBundleRejectsMissingDatabase(t *testing.T) {
	bundle := buildTestBundle(t, map[string]string{"nginx/http.conf": "# http"})
	_, _, err := unpackBackupBundle(bundle)
	if err == nil || !strings.Contains(err.Error(), "contains no database") {
		t.Fatalf("missing database error = %v", err)
	}
}
