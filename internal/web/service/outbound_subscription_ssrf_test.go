package service

import "testing"

func TestNamesInternalHostLegacyAndSocketForms(t *testing.T) {
	for _, host := range []string{
		"127.1",
		"0177.0.0.1",
		"0x7f.0.0.1",
		"2130706433",
		"169.254.43518",
		"/var/run/docker.sock",
		"@abstract",
		"env:",
		"localhost",
	} {
		if !namesInternalHost(host) {
			t.Errorf("namesInternalHost(%q) = false, want true", host)
		}
	}
	for _, host := range []string{"example.com", "8.8.8.8", "2606:4700:4700::1111"} {
		if namesInternalHost(host) {
			t.Errorf("namesInternalHost(%q) = true, want false", host)
		}
	}
}
