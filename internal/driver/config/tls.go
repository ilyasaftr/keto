// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"os"

	"github.com/ory/x/tlsx"
	"github.com/pkg/errors"
)

// EndpointTLSConfig builds the server TLS configuration for one serve
// endpoint from serve.<endpoint>.tls.* config, or returns nil when no
// TLS material is configured for the endpoint (plaintext, the previous
// behaviour; the deployment config is what turns TLS on).
//
// The profile is the Klawu internal CNSA-2.0-aligned one, matching
// tlsx.ClientTLSConfig on the client side: TLS 1.3 only and pure
// MLKEM1024 key establishment only. Upstream OEL v26.4.32 offers hybrid
// groups (X25519MLKEM768, SecP384r1MLKEM1024) with classical fallback;
// that list is deliberately not adopted here, because both ends of the
// Keto hops are Klawu-controlled. Callers must therefore pin
// CurvePreferences to MLKEM1024 themselves: Go's default client
// configuration does not offer the pure group.
//
// Client certificates are verified against serve.<endpoint>.tls.client_ca
// when configured. client_auth selects the mode: "optional"
// (VerifyClientCertIfGiven, the default when a client CA is set; callers
// that cannot present a certificate, such as Oathkeeper's remote_json
// authorizer, still get server-authenticated TLS), "required"
// (RequireAndVerifyClientCert), or "none". A half-configured cert/key
// pair, path+base64 for the same material, or a client_auth mode that
// disagrees with the client CA is a startup error: TLS misconfiguration
// must fail closed, never silently fall back to plaintext.
func (k *Config) EndpointTLSConfig(ctx context.Context, endpoint EndpointType) (*tls.Config, error) {
	prefix := "serve." + string(endpoint) + ".tls."
	get := func(key string) string { return k.p.StringF(prefix+key, "") }

	certPath, certBase64 := get("cert.path"), get("cert.base64")
	keyPath, keyBase64 := get("key.path"), get("key.base64")
	caPath, caBase64 := get("client_ca.path"), get("client_ca.base64")
	clientAuth := get("client_auth")

	if certPath == "" && certBase64 == "" && keyPath == "" && keyBase64 == "" &&
		caPath == "" && caBase64 == "" && clientAuth == "" {
		return nil, nil
	}
	if (certPath == "") == (certBase64 == "") || (keyPath == "") == (keyBase64 == "") {
		return nil, errors.Errorf("serve.%s.tls: exactly one of cert.path/cert.base64 and one of key.path/key.base64 must be set", endpoint)
	}
	if caPath != "" && caBase64 != "" {
		return nil, errors.Errorf("serve.%s.tls: client_ca.path and client_ca.base64 are mutually exclusive", endpoint)
	}
	hasClientCA := caPath != "" || caBase64 != ""
	if clientAuth == "" {
		if hasClientCA {
			clientAuth = "optional"
		} else {
			clientAuth = "none"
		}
	}
	var authType tls.ClientAuthType
	switch clientAuth {
	case "none":
		if hasClientCA {
			return nil, errors.Errorf("serve.%s.tls: client_auth \"none\" with a client_ca configured is contradictory", endpoint)
		}
		authType = tls.NoClientCert
	case "optional":
		authType = tls.VerifyClientCertIfGiven
	case "required":
		authType = tls.RequireAndVerifyClientCert
	default:
		return nil, errors.Errorf("serve.%s.tls: client_auth must be \"none\", \"optional\" or \"required\", got %q", endpoint, clientAuth)
	}
	if authType != tls.NoClientCert && !hasClientCA {
		return nil, errors.Errorf("serve.%s.tls: client_auth %q requires client_ca", endpoint, clientAuth)
	}

	var getCert tlsx.CertFunc
	if certPath != "" {
		errs := make(chan error, 1)
		var err error
		getCert, err = tlsx.GetCertificate(ctx, certPath, keyPath, errs)
		if err != nil {
			return nil, errors.WithStack(fmt.Errorf("serve.%s.tls: %w", endpoint, err))
		}
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case err := <-errs:
					k.l.WithError(err).Errorf("Failed to reload TLS certificate for %s endpoint, using previous certificate", endpoint)
				}
			}
		}()
	} else {
		cert, err := tlsx.CertificateFromBase64(certBase64, keyBase64)
		if err != nil {
			return nil, errors.WithStack(fmt.Errorf("serve.%s.tls: %w", endpoint, err))
		}
		getCert = func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &cert, nil }
	}

	cfg := &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.MLKEM1024},
		NextProtos:       []string{"h2", "http/1.1"},
		GetCertificate:   getCert,
		ClientAuth:       authType,
	}
	if hasClientCA {
		var caPEM []byte
		var err error
		if caPath != "" {
			caPEM, err = os.ReadFile(caPath) //nolint:gosec // operator-configured path
			if err != nil {
				return nil, errors.WithStack(fmt.Errorf("serve.%s.tls: reading client_ca: %w", endpoint, err))
			}
		} else {
			caPEM, err = base64.StdEncoding.DecodeString(caBase64)
			if err != nil {
				return nil, errors.WithStack(fmt.Errorf("serve.%s.tls: decoding client_ca.base64: %w", endpoint, err))
			}
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, errors.Errorf("serve.%s.tls: client_ca contains no usable certificates", endpoint)
		}
		cfg.ClientCAs = pool
	}
	k.l.Infof("Serving %s endpoint over HTTPS (TLS 1.3, MLKEM1024, client_auth=%s)", endpoint, clientAuth)
	return cfg, nil
}
