// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package keysetpagination

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPageTokenEncryptParseRoundTrip(t *testing.T) {
	var key [32]byte
	for i := range key {
		key[i] = byte(i + 1)
	}
	token := NewPageToken(Column{Name: "id", Order: OrderAscending, Value: "abc"})
	enc, err := token.Encrypt([][32]byte{key})
	require.NoError(t, err)
	parsed, err := ParsePageToken([][32]byte{key}, enc)
	require.NoError(t, err)
	require.Len(t, parsed.Columns(), 1)
	assert.Equal(t, "abc", parsed.Columns()[0].Value)
}

func TestPageTokenFailsClosedWithoutKeys(t *testing.T) {
	token := NewPageToken(Column{Name: "id", Order: OrderAscending, Value: "abc"})
	_, err := token.Encrypt(nil)
	assert.ErrorIs(t, err, ErrNoPaginationKeys)
	_, err = ParsePageToken(nil, "anything")
	assert.ErrorIs(t, err, ErrNoPaginationKeys)
}

func TestPageTokenRejectsWrongKey(t *testing.T) {
	var key, other [32]byte
	key[0] = 1
	other[0] = 2
	enc, err := NewPageToken(Column{Name: "id", Order: OrderAscending, Value: "abc"}).Encrypt([][32]byte{key})
	require.NoError(t, err)
	_, err = ParsePageToken([][32]byte{other}, enc)
	assert.Error(t, err)
}

func TestPageTokenHasVersionPrefix(t *testing.T) {
	var key [32]byte
	key[0] = 1
	enc, err := NewPageToken(Column{Name: "id", Order: OrderAscending, Value: "abc"}).Encrypt([][32]byte{key})
	require.NoError(t, err)
	assert.True(t, len(enc) > 3 && enc[:3] == "v1.", "token %q must carry the v1. version marker", enc)
}

func TestPageTokenRejectsUnversionedToken(t *testing.T) {
	var key [32]byte
	key[0] = 1
	enc, err := NewPageToken(Column{Name: "id", Order: OrderAscending, Value: "abc"}).Encrypt([][32]byte{key})
	require.NoError(t, err)

	// The old unversioned format is the same ciphertext without the marker.
	_, err = ParsePageToken([][32]byte{key}, enc[3:])
	assert.Error(t, err)

	// A marker for another version is rejected as well.
	_, err = ParsePageToken([][32]byte{key}, "v2."+enc[3:])
	assert.Error(t, err)
	_, err = ParsePageToken([][32]byte{key}, "v1.")
	assert.Error(t, err)
}

func TestPageTokenRejectsTamperedToken(t *testing.T) {
	var key [32]byte
	key[0] = 1
	enc, err := NewPageToken(Column{Name: "id", Order: OrderAscending, Value: "abc"}).Encrypt([][32]byte{key})
	require.NoError(t, err)

	tampered := []byte(enc)
	// Flip a ciphertext character well past the version marker and nonce.
	if tampered[len(tampered)-2] == 'A' {
		tampered[len(tampered)-2] = 'B'
	} else {
		tampered[len(tampered)-2] = 'A'
	}
	_, err = ParsePageToken([][32]byte{key}, string(tampered))
	assert.Error(t, err)

	_, err = ParsePageToken([][32]byte{key}, enc[:len(enc)-4])
	assert.Error(t, err)
}
