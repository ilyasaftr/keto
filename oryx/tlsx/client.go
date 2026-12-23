// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package tlsx

import "crypto/tls"

// ClientTLSConfig returns the CNSA-2.0-aligned TLS client configuration for
// Klawu-controlled (internal) endpoints: TLS 1.3 only and only the
// ML-KEM-1024 key-establishment group Go's standard library offers
// (SecP384r1MLKEM1024, the guidelines' transitional hybrid where pure
// MLKEM1024 is unavailable; crypto/tls has no pure MLKEM1024 group).
// Middle tiers are not offered on this internal surface: no smaller
// ML-KEM hybrid and no classical-only groups. The endpoint must therefore offer
// SecP384r1MLKEM1024 (lockstep with the terminating proxy configuration).
// Go TLS 1.3 cipher suites cannot be restricted in the standard library
// (named exception 6), so AES-256-only enforcement belongs to the
// terminating proxy.
//
// insecureSkipVerify must only be set from an explicit operator flag.
func ClientTLSConfig(insecureSkipVerify bool) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{
			tls.SecP384r1MLKEM1024,
		},
		//nolint:gosec // only set through an explicit scary operator flag
		InsecureSkipVerify: insecureSkipVerify,
	}
}
