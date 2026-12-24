// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

//go:build !commercial

// Package aead provides the authenticated cipher (AEAD) that seals opaque
// payloads such as pagination tokens.
//
// CNSA-2.0-aligned suite: AES-256-GCM is the only AEAD. Klawu controls both
// ends of every payload sealed here, so there is no fallback cipher.
package aead

import (
	"crypto/aes"
	"crypto/cipher"

	"github.com/pkg/errors"
)

// KeySize is the AES-256 key size in bytes. It is the single source for the
// key length every caller must derive.
const KeySize = 32

// New returns the AES-256-GCM AEAD that seals opaque payloads under the
// given key. The random-nonce variant generates a fresh 96-bit nonce per
// Seal and prepends it to the ciphertext, and extracts it on Open, so
// callers must not supply or strip a nonce themselves. A given key must
// not seal more than 2^32 payloads (random-nonce collision bound); rotate
// the pagination secret well before that.
func New(key [KeySize]byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, errors.Wrap(err, "cannot create AES-256 cipher")
	}
	a, err := cipher.NewGCMWithRandomNonce(block)
	return a, errors.Wrap(err, "cannot create AES-256-GCM AEAD")
}
