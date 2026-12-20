package singbox

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// BundledVersion is the sing-box build shipped with xs-ui releases; keep it in
// sync with SINGBOX_VERSION in .github/workflows/release.yml.
const BundledVersion = "1.14.10"

// bundledAssetName maps the runtime to the asset built by the xs-ui release.
func bundledAssetName() (string, bool) {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		return "sing-box-windows-amd64.zip", true
	}
	if runtime.GOOS != "linux" {
		return "", false
	}
	switch runtime.GOARCH {
	case "amd64", "arm64", "386", "s390x":
		return "sing-box-linux-" + runtime.GOARCH + ".tar.gz", true
	}
	return "", false
}

// Install downloads the sing-box release for this platform next to the panel
// binary and records its version; an empty version means "latest".
func Install(ctx context.Context, version string, force bool) (string, error) {
	if !force {
		if recorded := ReadVersionFile(); recorded != "" && (version == "" || strings.TrimPrefix(version, "v") == recorded) {
			if _, err := os.Stat(BinPath()); err == nil {
				return recorded, nil
			}
		}
	}
	if version == "" {
		if name, ok := bundledAssetName(); ok {
			url := "https://github.com/yangxiaobai118/xs-ui/releases/latest/download/" + name
			if archive, err := download(ctx, url); err == nil {
				if binary, err := extractBinary(archive, name, goos()); err == nil {
					if err := os.MkdirAll(filepath.Dir(BinPath()), 0o755); err == nil {
						if err := os.WriteFile(BinPath(), binary, 0o755); err == nil {
							if err := WriteVersionFile(BundledVersion); err == nil {
								return BundledVersion, nil
							}
						}
					}
				}
			}
		}
	}
	release, err := resolveRelease(ctx, version)
	if err != nil {
		return "", err
	}
	asset, err := assetFor(release, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	archive, err := download(ctx, asset)
	if err != nil {
		return "", err
	}
	binary, err := extractBinary(archive, asset, goos())
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(BinPath()), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(BinPath(), binary, 0o755); err != nil {
		return "", err
	}
	if err := WriteVersionFile(release.Version); err != nil {
		return "", err
	}
	return release.Version, nil
}

type releaseInfo struct {
	Version string
	Assets  []releaseAsset
}

type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

func goos() string { return runtime.GOOS }

func resolveRelease(ctx context.Context, version string) (releaseInfo, error) {
	url := "https://api.github.com/repos/SagerNet/sing-box/releases/latest"
	if version != "" {
		tag := version
		if !strings.HasPrefix(tag, "v") {
			tag = "v" + tag
		}
		url = "https://api.github.com/repos/SagerNet/sing-box/releases/tags/" + tag
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return releaseInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return releaseInfo{}, fmt.Errorf("query sing-box release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return releaseInfo{}, fmt.Errorf("query sing-box release: HTTP %d", resp.StatusCode)
	}
	var payload struct {
		TagName string         `json:"tag_name"`
		Assets  []releaseAsset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return releaseInfo{}, err
	}
	return releaseInfo{Version: strings.TrimPrefix(payload.TagName, "v"), Assets: payload.Assets}, nil
}

func assetFor(release releaseInfo, goos, goarch string) (string, error) {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	suffix := fmt.Sprintf("%s-%s%s", goos, goarch, ext)
	for _, asset := range release.Assets {
		if strings.HasSuffix(asset.Name, suffix) {
			return asset.URL, nil
		}
	}
	return "", fmt.Errorf("no sing-box asset for %s-%s in %s", goos, goarch, release.Version)
}

func download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download sing-box: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download sing-box: HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func extractBinary(archive []byte, url, goos string) ([]byte, error) {
	binName := "sing-box"
	if goos == "windows" {
		binName += ".exe"
		return extractZip(archive, binName)
	}
	return extractTarGz(archive, binName)
}

func extractTarGz(data []byte, binName string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && filepath.Base(header.Name) == binName {
			return io.ReadAll(reader)
		}
	}
	return nil, fmt.Errorf("sing-box binary not found in archive")
}

func extractZip(data []byte, binName string) ([]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, file := range reader.File {
		if filepath.Base(file.Name) != binName {
			continue
		}
		opened, err := file.Open()
		if err != nil {
			return nil, err
		}
		defer opened.Close()
		return io.ReadAll(opened)
	}
	return nil, fmt.Errorf("sing-box binary not found in archive")
}
