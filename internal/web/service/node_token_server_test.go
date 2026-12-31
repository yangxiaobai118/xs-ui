package service

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestNodeUpdateKeepsStoredTokenOnlyForSameServer(t *testing.T) {
	setupConflictDB(t)
	svc := &NodeService{}

	token := "initial-token"
	view, err := svc.CreateFromRequest(&NodeMutationRequest{
		Name: "bound", Scheme: "https", Address: "127.0.0.1", Port: 2096, ApiToken: &token, Enable: true,
	})
	if err != nil {
		t.Fatalf("create node: %v", err)
	}

	if err := svc.UpdateFromRequest(view.Id, &NodeMutationRequest{
		Name: "bound", Scheme: "https", Address: "127.0.0.2", Port: 2096, Enable: true,
	}); err == nil || !strings.Contains(err.Error(), "belongs to the server") {
		t.Fatalf("moving the node to another address without a token: err = %v, want the token-binding refusal", err)
	}
	if got := rawStoredNodeToken(t, view.Id); got != token {
		t.Fatalf("refused update changed the stored token to %q", got)
	}

	if err := svc.UpdateFromRequest(view.Id, &NodeMutationRequest{
		Name: "bound", Scheme: "https", Address: "127.0.0.1", Port: 2097, Enable: true,
	}); err == nil || !strings.Contains(err.Error(), "belongs to the server") {
		t.Fatalf("moving the node to another port without a token: err = %v, want the token-binding refusal", err)
	}

	if err := svc.UpdateFromRequest(view.Id, &NodeMutationRequest{
		Name: "bound-renamed", Scheme: "https", Address: "127.0.0.1", Port: 2096, Enable: true,
	}); err != nil {
		t.Fatalf("same server without a token must keep it: %v", err)
	}
	if got := rawStoredNodeToken(t, view.Id); got != token {
		t.Fatalf("stored token after a same-server update = %q, want %q", got, token)
	}

	replacement := "next-server-token"
	if err := svc.UpdateFromRequest(view.Id, &NodeMutationRequest{
		Name: "bound", Scheme: "https", Address: "127.0.0.2", Port: 2096, ApiToken: &replacement, Enable: true,
	}); err != nil {
		t.Fatalf("moving the node with its new token: %v", err)
	}
	if got := rawStoredNodeToken(t, view.Id); got != replacement {
		t.Fatalf("stored token after the move = %q, want %q", got, replacement)
	}
}

func TestNodeRuntimeUpdateRefusesStoredTokenForAnotherServer(t *testing.T) {
	setupConflictDB(t)
	svc := &NodeService{}

	token := "runtime-token"
	view, err := svc.CreateFromRequest(&NodeMutationRequest{
		Name: "runtime-bound", Scheme: "https", Address: "127.0.0.1", Port: 2096, ApiToken: &token, Enable: true,
	})
	if err != nil {
		t.Fatalf("create node: %v", err)
	}

	if _, err := svc.RuntimeNodeFromRequest(view.Id, &NodeMutationRequest{
		Name: "runtime-bound", Scheme: "https", Address: "198.51.100.7", Port: 2096, Enable: true,
	}); err == nil || !strings.Contains(err.Error(), "belongs to the server") {
		t.Fatalf("runtime request to another address without a token: err = %v, want the token-binding refusal", err)
	}
	n, err := svc.RuntimeNodeFromRequest(view.Id, &NodeMutationRequest{
		Name: "runtime-bound", Scheme: "https", Address: "127.0.0.1", Port: 2096, Enable: true,
	})
	if err != nil {
		t.Fatalf("runtime request to the same server without a token: %v", err)
	}
	if n.ApiToken != token {
		t.Fatalf("runtime node token = %q, want the stored plaintext token", n.ApiToken)
	}
}

func TestNodeUpdateKeepsTokenWhenTheSameCertificateStaysPinned(t *testing.T) {
	setupConflictDB(t)
	svc := &NodeService{}

	rawPin := bytes.Repeat([]byte{0xab}, 32)
	hexPin := strings.Repeat("ab", 32)
	base64Pin := base64.StdEncoding.EncodeToString(rawPin)
	token := "pinned-token"
	view, err := svc.CreateFromRequest(&NodeMutationRequest{
		Name: "pinned", Scheme: "https", Address: "127.0.0.1", Port: 2096, ApiToken: &token, Enable: true,
		TlsVerifyMode: "pin", PinnedCertSha256: hexPin,
	})
	if err != nil {
		t.Fatalf("create pinned node: %v", err)
	}

	if err := svc.UpdateFromRequest(view.Id, &NodeMutationRequest{
		Name: "pinned", Scheme: "https", Address: "127.0.0.2", Port: 2096, Enable: true,
		TlsVerifyMode: "pin", PinnedCertSha256: base64Pin,
	}); err != nil {
		t.Fatalf("same pin in another notation must keep the token: %v", err)
	}
	if got := rawStoredNodeToken(t, view.Id); got != token {
		t.Fatalf("stored token after the pinned move = %q, want %q", got, token)
	}

	otherPin := strings.Repeat("cd", 32)
	if err := svc.UpdateFromRequest(view.Id, &NodeMutationRequest{
		Name: "pinned", Scheme: "https", Address: "127.0.0.2", Port: 2096, Enable: true,
		TlsVerifyMode: "pin", PinnedCertSha256: otherPin,
	}); err == nil || !strings.Contains(err.Error(), "belongs to the server") {
		t.Fatalf("a new pin without its token: err = %v, want the token-binding refusal", err)
	}
}
