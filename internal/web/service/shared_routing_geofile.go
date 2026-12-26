package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

var (
	sharedRoutingGeofileMu sync.Mutex
	// Test hook: production updates the node's asset folder through the normal geofile path.
	downloadSharedRoutingGeofile = func(name string) error {
		return (&ServerService{}).UpdateGeofile(name)
	}
)

func ensureSharedRoutingGeofiles(ctx context.Context, rules []map[string]any) error {
	missing := missingSharedRoutingGeofiles(rules)
	if len(missing) == 0 {
		return nil
	}
	sharedRoutingGeofileMu.Lock()
	defer sharedRoutingGeofileMu.Unlock()
	missing = missingSharedRoutingGeofiles(rules)
	for _, name := range missing {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := downloadSharedRoutingGeofile(name); err != nil {
			return fmt.Errorf("geo database %s could not be downloaded: %w", name, err)
		}
	}
	return nil
}

func missingSharedRoutingGeofiles(rules []map[string]any) []string {
	needed := map[string]struct{}{}
	for _, rule := range rules {
		collectSharedRoutingGeofiles(rule, needed)
	}
	missing := make([]string, 0, len(needed))
	for name := range needed {
		if _, ok := geofileAllowlist[name]; !ok {
			continue
		}
		if info, err := os.Stat(filepath.Join(assetDir(), name)); err == nil && info.Mode().IsRegular() {
			continue
		}
		missing = append(missing, name)
	}
	slices.Sort(missing)
	return missing
}

func collectSharedRoutingGeofiles(value any, files map[string]struct{}) {
	switch v := value.(type) {
	case map[string]any:
		for _, child := range v {
			collectSharedRoutingGeofiles(child, files)
		}
	case []any:
		for _, child := range v {
			collectSharedRoutingGeofiles(child, files)
		}
	case string:
		for _, name := range sharedRoutingGeofileNames(v) {
			files[name] = struct{}{}
		}
	}
}

func sharedRoutingGeofileNames(value string) []string {
	token := strings.TrimSpace(value)
	for strings.HasPrefix(token, "!") {
		token = strings.TrimPrefix(token, "!")
	}
	switch {
	case strings.HasPrefix(token, "geosite:"):
		return []string{"geosite.dat"}
	case strings.HasPrefix(token, "geoip:"):
		return []string{"geoip.dat"}
	}
	for _, prefix := range []string{"ext-domain:", "ext-site:", "ext-ip:", "ext:"} {
		if !strings.HasPrefix(token, prefix) {
			continue
		}
		rest := strings.TrimPrefix(token, prefix)
		name, _, ok := strings.Cut(rest, ":")
		if ok && name != "" {
			return []string{name}
		}
		return nil
	}
	return nil
}
