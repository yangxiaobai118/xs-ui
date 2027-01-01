package xray

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	// ErrExecutableNotRegular reports a candidate binary path that is not a regular file.
	ErrExecutableNotRegular = errors.New("xray executable is not a regular file")
	// ErrExecutableChanged reports a binary whose stat identity changed while being probed.
	ErrExecutableChanged = errors.New("xray executable changed during probe")
	// ErrUnrecognizedVersionOutput reports -version output that does not name an Xray version.
	ErrUnrecognizedVersionOutput = errors.New("unrecognized xray -version output")
)

// ExecutableSnapshot records stat metadata for one regular candidate executable.
type ExecutableSnapshot struct {
	Path string
	info os.FileInfo
}

// SameExecutableFileInfo reports whether two stat results describe the same unchanged file.
func SameExecutableFileInfo(a, b os.FileInfo) bool {
	return a != nil && b != nil &&
		os.SameFile(a, b) &&
		a.Mode() == b.Mode() &&
		a.Size() == b.Size() &&
		a.ModTime().Equal(b.ModTime())
}

// ResolveExecutablePath locates a regular executable, trying a .exe suffix on Windows.
func ResolveExecutablePath(binaryPath string) (string, os.FileInfo, error) {
	if binaryPath == "" {
		return "", nil, os.ErrNotExist
	}
	info, err := os.Stat(binaryPath)
	if err != nil && os.IsNotExist(err) && runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(binaryPath), ".exe") {
		alt := binaryPath + ".exe"
		if altInfo, altErr := os.Stat(alt); altErr == nil {
			binaryPath, info, err = alt, altInfo, nil
		}
	}
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, ErrExecutableNotRegular
	}
	return binaryPath, info, nil
}

// SnapshotExecutable captures stat metadata for binaryPath as a regular file.
func SnapshotExecutable(binaryPath string) (ExecutableSnapshot, error) {
	resolved, info, err := ResolveExecutablePath(binaryPath)
	if err != nil {
		return ExecutableSnapshot{}, err
	}
	return ExecutableSnapshot{Path: resolved, info: info}, nil
}

// MatchesCurrent reports whether the snapshotted path still points to the same regular file.
func (s ExecutableSnapshot) MatchesCurrent() bool {
	if s.Path == "" || s.info == nil {
		return false
	}
	resolved, cur, err := ResolveExecutablePath(s.Path)
	return err == nil && resolved == s.Path && SameExecutableFileInfo(s.info, cur)
}

func parseVersionOutput(data []byte) (string, error) {
	firstLine, _, _ := bytes.Cut(bytes.TrimSpace(data), []byte("\n"))
	fields := bytes.Fields(firstLine)
	if len(fields) < 2 || !bytes.EqualFold(fields[0], []byte("Xray")) {
		return "", ErrUnrecognizedVersionOutput
	}
	return string(fields[1]), nil
}

// ProbeVersion runs binaryPath -version under xrayVersionTimeout and verifies that the
// executable's stat identity did not change across the probe.
func ProbeVersion(ctx context.Context, binaryPath string) (string, ExecutableSnapshot, error) {
	resolved, before, err := ResolveExecutablePath(binaryPath)
	if err != nil {
		return "", ExecutableSnapshot{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, xrayVersionTimeout)
	defer cancel()
	data, err := exec.CommandContext(probeCtx, resolved, "-version").Output()
	if err != nil {
		if probeCtx.Err() != nil {
			return "", ExecutableSnapshot{}, probeCtx.Err()
		}
		return "", ExecutableSnapshot{}, err
	}
	version, err := parseVersionOutput(data)
	if err != nil {
		return "", ExecutableSnapshot{}, err
	}
	resolvedAfter, after, err := ResolveExecutablePath(binaryPath)
	if err != nil || resolvedAfter != resolved || !SameExecutableFileInfo(before, after) {
		return "", ExecutableSnapshot{}, ErrExecutableChanged
	}
	return version, ExecutableSnapshot{Path: resolved, info: after}, nil
}
