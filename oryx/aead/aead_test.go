// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

//go:build !commercial

package aead

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAESGCMRoundTrip(t *testing.T) {
	var key [KeySize]byte
	for i := range key {
		key[i] = byte(i)
	}
	a, err := New(key)
	require.NoError(t, err)
	// Random-nonce GCM: nonce is managed by the AEAD and prepended by Seal.
	assert.Equal(t, 0, a.NonceSize())
	assert.Equal(t, 28, a.Overhead()) // 12-byte nonce + 16-byte tag

	sealed := a.Seal(nil, nil, []byte("page-token"), []byte("ctx"))
	opened, err := a.Open(nil, nil, sealed, []byte("ctx"))
	require.NoError(t, err)
	assert.Equal(t, "page-token", string(opened))

	// A fresh random nonce per Seal: identical plaintext seals differently.
	sealed2 := a.Seal(nil, nil, []byte("page-token"), []byte("ctx"))
	assert.NotEqual(t, sealed, sealed2)

	// Wrong additional data and wrong key both fail closed.
	_, err = a.Open(nil, nil, sealed, []byte("other"))
	assert.Error(t, err)
	var otherKey [KeySize]byte
	other, err := New(otherKey)
	require.NoError(t, err)
	_, err = other.Open(nil, nil, sealed, []byte("ctx"))
	assert.Error(t, err)
}
