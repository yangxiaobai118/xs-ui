package singbox

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
const BundledVersion = "1.14.11"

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
				sums, sumErr := download(ctx, url+".sha256")
				if sumErr != nil {
					return "", fmt.Errorf("download bundled sing-box checksum: %w", sumErr)
				}
				if err := verifyArchiveSHA256(archive, string(sums)); err != nil {
					return "", err
				}
				if binary, err := extractBinary(archive, name, goos()); err == nil {
					if err := writeBinaryAtomic(BinPath(), binary); err != nil {
						return "", err
					}
					if err := WriteVersionFile(BundledVersion); err != nil {
						return "", err
					}
					return BundledVersion, nil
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
	archive, err := download(ctx, asset.URL)
	if err != nil {
		return "", err
	}
	if digest := assetDigestSHA256(asset.Digest); digest != "" {
		if err := verifyArchiveSHA256(archive, digest); err != nil {
			return "", err
		}
	}
	binary, err := extractBinary(archive, asset.Name, goos())
	if err != nil {
		return "", err
	}
	if err := writeBinaryAtomic(BinPath(), binary); err != nil {
		return "", err
	}
	if err := WriteVersionFile(release.Version); err != nil {
		return "", err
	}
	return release.Version, nil
}

func verifyArchiveSHA256(data []byte, sums string) error {
	fields := strings.Fields(strings.TrimSpace(sums))
	if len(fields) == 0 {
		return fmt.Errorf("sing-box checksum file is empty")
	}
	expected := strings.ToLower(fields[0])
	expected = strings.TrimPrefix(expected, "sha256:")
	if len(expected) != 64 {
		return fmt.Errorf("sing-box checksum is malformed")
	}
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != expected {
		return fmt.Errorf("sing-box archive SHA-256 mismatch: expected %s, got %s", expected, actual)
	}
	return nil
}

func assetDigestSHA256(digest string) string {
	digest = strings.TrimSpace(strings.ToLower(digest))
	if rest, ok := strings.CutPrefix(digest, "sha256:"); ok && len(rest) == 64 {
		return rest
	}
	return ""
}

func writeBinaryAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sing-box-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}

type releaseInfo struct {
	Version string
	Assets  []releaseAsset
}

type releaseAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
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

func assetFor(release releaseInfo, goos, goarch string) (releaseAsset, error) {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	suffix := fmt.Sprintf("%s-%s%s", goos, goarch, ext)
	for _, asset := range release.Assets {
		if strings.HasSuffix(asset.Name, suffix) {
			return asset, nil
		}
	}
	return releaseAsset{}, fmt.Errorf("no sing-box asset for %s-%s in %s", goos, goarch, release.Version)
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
