package service

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/nginx"
)

// DetectACMEWebroot finds the directory nginx serves ACME challenges from.
func (s *OpsService) DetectACMEWebroot() string {
	if env, err := nginx.Detect(); err == nil {
		if out, err := exec.CommandContext(context.Background(), env.Binary, "-T").CombinedOutput(); err == nil {
			if webroot := webrootFromNginx(string(out)); webroot != "" {
				return webroot
			}
		}
	}
	return firstExistingDir(
		"/var/www/html",
		"/var/www/letsencrypt",
		"/usr/share/nginx/html",
		"/var/www",
	)
}

func webrootFromNginx(config string) string {
	scanner := bufio.NewScanner(strings.NewReader(config))
	inHTTPServer := false
	acmeChallenge := false
	candidate := ""
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "server") {
			inHTTPServer = false
			acmeChallenge = false
		}
		if strings.Contains(line, "listen") && strings.Contains(line, "80") {
			inHTTPServer = true
		}
		if strings.Contains(line, "acme-challenge") {
			acmeChallenge = true
		}
		if strings.HasPrefix(line, "root ") && strings.HasSuffix(line, ";") {
			value := strings.TrimSuffix(strings.TrimPrefix(line, "root "), ";")
			value = strings.TrimSpace(strings.Trim(value, `"`))
			if value == "" {
				continue
			}
			if acmeChallenge {
				return value
			}
			if candidate == "" && inHTTPServer {
				candidate = value
			}
		}
	}
	return candidate
}

func firstExistingDir(dirs ...string) string {
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return "/var/www/html"
}
