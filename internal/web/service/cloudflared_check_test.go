package service

import "testing"

func TestCloudflaredOriginPattern(t *testing.T) {
	config := `tunnel: abc
ingress:
  - hostname: manager.example.com
    service: http://127.0.0.1:47906
  - hostname: secure.example.com
    service: https://localhost:8443
    originRequest:
      noTLSVerify: true
`
	matches := map[string]string{}
	for _, match := range cloudflaredOriginPattern.FindAllStringSubmatch(config, -1) {
		matches[match[2]] = match[1]
	}
	if matches["47906"] != "http" {
		t.Fatalf("port 47906 scheme = %q", matches["47906"])
	}
	if matches["8443"] != "https" {
		t.Fatalf("port 8443 scheme = %q", matches["8443"])
	}
	if _, ok := matches["9999"]; ok {
		t.Fatal("unexpected port matched")
	}
}
