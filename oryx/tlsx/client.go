// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package tlsx

import "crypto/tls"

// ClientTLSConfig returns the CNSA-2.0-aligned TLS client configuration for
// Klawu-controlled (internal) endpoints: TLS 1.3 only, pure MLKEM1024
// only (Go 1.27 crypto/tls offers it; proven Go-to-Go by handshake test).
// SecP384r1MLKEM1024 is deliberately not listed second: Go has a fixed
// internal preference for the hybrid when both groups are offered, so
// listing it would silently negotiate the transitional hybrid against
// Go peers. The hybrid stays transitional-only for OpenSSL peers
// (Postgres/Redis) in their own client configurations, not here.
// Middle tiers are not offered on this internal surface: no smaller
// ML-KEM hybrid and no classical-only groups.
// Go TLS 1.3 cipher suites cannot be restricted in the standard library
// (named exception 6), so AES-256-only enforcement belongs to the
// terminating proxy.
//
// insecureSkipVerify must only be set from an explicit operator flag.
func ClientTLSConfig(insecureSkipVerify bool) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{
			tls.MLKEM1024,
		},
		//nolint:gosec // only set through an explicit scary operator flag
		InsecureSkipVerify: insecureSkipVerify,
	}
}
