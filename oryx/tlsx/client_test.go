// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package tlsx

import (
	"crypto/mldsa"
	"crypto/tls"
	"net"
	"testing"
)

// TestClientTLSConfig_PureMLKEM1024Handshake proves the client config
// negotiates pure MLKEM1024 against a Go TLS 1.3 server offering both
// ML-KEM-1024 groups, with an ML-DSA-87 server certificate.
func TestClientTLSConfig_PureMLKEM1024Handshake(t *testing.T) {
	key, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		t.Fatalf("generate ML-DSA-87 key: %v", err)
	}
	cert, err := CreateSelfSignedTLSCertificate(key)
	if err != nil {
		t.Fatalf("create test certificate: %v", err)
	}
	serverConfig := &tls.Config{
		Certificates: []tls.Certificate{*cert},
		MinVersion:   tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{
			tls.MLKEM1024,
			tls.SecP384r1MLKEM1024,
		},
	}
	clientConfig := ClientTLSConfig(true) // test certificate is self-signed
	if got := clientConfig.CurvePreferences[0]; got != tls.MLKEM1024 {
		t.Fatalf("first CurvePreference = %v, want MLKEM1024", got)
	}

	clientConn, serverConn := net.Pipe()
	defer func() { _ = clientConn.Close() }()
	defer func() { _ = serverConn.Close() }()

	server := tls.Server(serverConn, serverConfig)
	client := tls.Client(clientConn, clientConfig)
	errCh := make(chan error, 1)
	go func() { errCh <- server.Handshake() }()
	if err := client.Handshake(); err != nil {
		t.Fatalf("client handshake: %v", err)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("server handshake: %v", err)
	}
	if got := client.ConnectionState().CurveID; got != tls.MLKEM1024 {
		t.Fatalf("negotiated CurveID = %v, want MLKEM1024", got)
	}
}
