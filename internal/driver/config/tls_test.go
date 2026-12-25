// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/ory/x/configx"
	"github.com/ory/x/logrusx"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testCA struct {
	cert    *x509.Certificate
	key     *mldsa.PrivateKey
	certPEM []byte
}

func makeCA(t *testing.T, cn string) testCA {
	t.Helper()
	key, err := mldsa.GenerateKey(mldsa.MLDSA87())
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return testCA{cert: cert, key: key, certPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

func (ca testCA) issue(t *testing.T, cn string, server bool) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := mldsa.GenerateKey(mldsa.MLDSA87())
	require.NoError(t, err)
	usage := x509.ExtKeyUsageClientAuth
	if server {
		usage = x509.ExtKeyUsageServerAuth
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: cn},
		DNSNames:     []string{"keto", "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{usage},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, key.Public(), ca.key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func tlsConfigFor(t *testing.T, values map[string]any) (*tls.Config, error) {
	t.Helper()
	opts := []configx.OptionModifier{configx.WithValue("dsn", "foo")}
	for k, v := range values {
		opts = append(opts, configx.WithValue(k, v))
	}
	cfg, err := NewDefault(context.Background(), pflag.NewFlagSet("test", pflag.ContinueOnError), logrusx.New("", ""), opts...)
	require.NoError(t, err)
	return cfg.EndpointTLSConfig(context.Background(), EndpointRead)
}

func handshake(t *testing.T, serverCfg, clientCfg *tls.Config) (*tls.ConnectionState, error) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", serverCfg)
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()
	errCh := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer func() { _ = conn.Close() }()
		errCh <- conn.(*tls.Conn).HandshakeContext(context.Background())
	}()
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", ln.Addr().String(), clientCfg)
	if err != nil {
		select {
		case serverErr := <-errCh:
			t.Logf("server handshake error (expected on client failure): %v", serverErr)
		case <-time.After(5 * time.Second):
		}
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	// TLS 1.3 lets the client finish before the server rejects a
	// missing/invalid client certificate, so surface the server error.
	if err := <-errCh; err != nil {
		return nil, err
	}
	state := conn.ConnectionState()
	return &state, nil
}

func TestEndpointTLS_PureMLKEM1024AndClientAuthModes(t *testing.T) {
	ca := makeCA(t, "test-ca")
	otherCA := makeCA(t, "other-ca")
	serverCert, serverKey := ca.issue(t, "keto", true)
	clientCert, clientKey := ca.issue(t, "core-backend", false)
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(ca.certPEM))
	otherPool := x509.NewCertPool()
	require.True(t, otherPool.AppendCertsFromPEM(otherCA.certPEM))
	pinned := func() *tls.Config {
		return &tls.Config{MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.MLKEM1024}, RootCAs: pool, ServerName: "keto"}
	}

	base := map[string]any{
		"serve.read.tls.cert.base64":      b64(serverCert),
		"serve.read.tls.key.base64":       b64(serverKey),
		"serve.read.tls.client_ca.base64": b64(ca.certPEM),
	}

	t.Run("optional accepts no client cert and negotiates pure MLKEM1024", func(t *testing.T) {
		cfg, err := tlsConfigFor(t, base)
		require.NoError(t, err)
		require.NotNil(t, cfg)
		state, err := handshake(t, cfg, pinned())
		require.NoError(t, err)
		assert.Equal(t, tls.MLKEM1024, state.CurveID)
		assert.Equal(t, uint16(tls.VersionTLS13), state.Version)
	})

	t.Run("required rejects missing client cert, accepts valid one", func(t *testing.T) {
		values := map[string]any{}
		for k, v := range base {
			values[k] = v
		}
		values["serve.read.tls.client_auth"] = "required"
		cfg, err := tlsConfigFor(t, values)
		require.NoError(t, err)
		_, err = handshake(t, cfg, pinned())
		assert.Error(t, err)

		pair, err := tls.X509KeyPair(clientCert, clientKey)
		require.NoError(t, err)
		withCert := pinned()
		withCert.Certificates = []tls.Certificate{pair}
		state, err := handshake(t, cfg, withCert)
		require.NoError(t, err)
		assert.Equal(t, tls.MLKEM1024, state.CurveID)
	})

	t.Run("wrong CA is rejected", func(t *testing.T) {
		cfg, err := tlsConfigFor(t, base)
		require.NoError(t, err)
		wrong := pinned()
		wrong.RootCAs = otherPool
		_, err = handshake(t, cfg, wrong)
		assert.Error(t, err)
	})

	t.Run("classical-only client is rejected", func(t *testing.T) {
		cfg, err := tlsConfigFor(t, base)
		require.NoError(t, err)
		classical := pinned()
		classical.CurvePreferences = []tls.CurveID{tls.X25519}
		_, err = handshake(t, cfg, classical)
		assert.Error(t, err)
	})

	t.Run("default Go client config does not offer pure MLKEM1024", func(t *testing.T) {
		// Pins the caller requirement: plain http.Client/DefaultTransport
		// cannot talk to this listener; callers must pin CurvePreferences.
		cfg, err := tlsConfigFor(t, base)
		require.NoError(t, err)
		def := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, ServerName: "keto"}
		_, err = handshake(t, cfg, def)
		assert.Error(t, err)
	})
}

func TestEndpointTLS_ConfigValidation(t *testing.T) {
	ca := makeCA(t, "test-ca")
	serverCert, serverKey := ca.issue(t, "keto", true)

	cfg, err := tlsConfigFor(t, map[string]any{})
	require.NoError(t, err)
	assert.Nil(t, cfg, "no TLS material means plaintext listener")

	_, err = tlsConfigFor(t, map[string]any{"serve.read.tls.cert.base64": b64(serverCert)})
	assert.Error(t, err, "half a pair must fail closed")

	_, err = tlsConfigFor(t, map[string]any{
		"serve.read.tls.cert.base64": b64(serverCert),
		"serve.read.tls.key.base64":  b64(serverKey),
		"serve.read.tls.client_auth": "required",
	})
	assert.Error(t, err, "required without client_ca must fail")

	_, err = tlsConfigFor(t, map[string]any{
		"serve.read.tls.cert.base64":      b64(serverCert),
		"serve.read.tls.key.base64":       b64(serverKey),
		"serve.read.tls.client_ca.base64": b64(ca.certPEM),
		"serve.read.tls.client_auth":      "none",
	})
	assert.Error(t, err, "none with client_ca is contradictory")

	// An invalid client_auth value is rejected by config schema
	// validation at load time, before EndpointTLSConfig runs.
	_, err = NewDefault(context.Background(), pflag.NewFlagSet("test", pflag.ContinueOnError), logrusx.New("", ""),
		configx.WithValue("dsn", "foo"),
		configx.WithValue("serve.read.tls.cert.base64", b64(serverCert)),
		configx.WithValue("serve.read.tls.key.base64", b64(serverKey)),
		configx.WithValue("serve.read.tls.client_auth", "sometimes"),
	)
	assert.Error(t, err)
}
