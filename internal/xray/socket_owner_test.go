package xray

import (
	"errors"
	"net"
	"os"
	"testing"
)

func TestProcessListeningSocketsFindsOwnedListener(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)

	sockets, err := ProcessListeningSockets(os.Getpid())
	if errors.Is(err, ErrSocketOwnershipUnavailable) {
		t.Skipf("socket ownership unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, socket := range sockets {
		if socket.Listening && (socket.Network == "tcp" || socket.Network == "tcp6") && socket.LocalPort == port {
			return
		}
	}
	t.Fatalf("owned listener on port %d was not reported by %d sockets", port, len(sockets))
}

func TestVerifyConnectedTCPPeerMatchesOwnedConnection(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()
	client, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server := <-accepted
	if server != nil {
		defer server.Close()
	}

	err = VerifyConnectedTCPPeer(os.Getpid(), client.LocalAddr().(*net.TCPAddr), client.RemoteAddr().(*net.TCPAddr))
	if errors.Is(err, ErrSocketOwnershipUnavailable) {
		t.Skipf("socket ownership unavailable: %v", err)
	}
	if err != nil {
		t.Fatalf("owned connection rejected: %v", err)
	}
}
