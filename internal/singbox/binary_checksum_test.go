package singbox

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestVerifyArchiveSHA256(t *testing.T) {
	data := []byte("sing-box archive fixture")
	sum := sha256.Sum256(data)
	good := hex.EncodeToString(sum[:])
	if err := verifyArchiveSHA256(data, good+"  sing-box-linux-amd64.tar.gz\n"); err != nil {
		t.Fatalf("valid checksum rejected: %v", err)
	}
	if err := verifyArchiveSHA256(data, "sha256:"+good); err != nil {
		t.Fatalf("asset digest rejected: %v", err)
	}
	if err := verifyArchiveSHA256(append(data, '!'), good); err == nil {
		t.Fatal("mismatched archive accepted")
	}
	if err := verifyArchiveSHA256(data, "not-a-checksum"); err == nil {
		t.Fatal("malformed checksum accepted")
	}
}

func TestAssetDigestSHA256(t *testing.T) {
	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if got := assetDigestSHA256("sha256:" + digest); got != digest {
		t.Fatalf("digest = %q, want %q", got, digest)
	}
	if got := assetDigestSHA256("md5:abc"); got != "" {
		t.Fatalf("unexpected digest %q", got)
	}
}
