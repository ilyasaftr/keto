// Copyright © 2023 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package driver

import (
	"crypto/mldsa"
	"testing"

	"github.com/ory/x/tlsx"
)

func BenchmarkCertificateGeneration(b *testing.B) {
	b.Run("ML-DSA-87", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			key, err := mldsa.GenerateKey(mldsa.MLDSA87())
			if err != nil {
				b.Fatalf("could not create key: %v", err)
			}
			if _, err = tlsx.CreateSelfSignedTLSCertificate(key); err != nil {
				b.Fatalf("could not create TLS certificate: %v", err)
			}
		}
	})
}
