package service

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/singbox"
)

// GenerateECHKeyPair asks the sing-box binary for an ECH key/config pair.
func (s *SingboxService) GenerateECHKeyPair(domain string) (map[string]string, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		domain = "example.com"
	}
	out, err := exec.CommandContext(context.Background(), singbox.BinPath(), "generate", "ech-keypair", domain).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return nil, fmt.Errorf("generate ECH keypair: %s", text)
	}
	result := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if key, value, ok := strings.Cut(line, ":"); ok {
			name := strings.ToLower(strings.TrimSpace(key))
			switch {
			case strings.Contains(name, "ech key"):
				result["key"] = strings.TrimSpace(value)
			case strings.Contains(name, "ech config"):
				result["config"] = strings.TrimSpace(value)
			}
		}
	}
	if result["key"] == "" || result["config"] == "" {
		return nil, fmt.Errorf("unexpected ECH output: %s", text)
	}
	return result, nil
}
