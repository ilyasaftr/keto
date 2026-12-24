// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"context"
	"testing"

	"github.com/ory/x/configx"
	"github.com/ory/x/logrusx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func configWithPaginationSecrets(t *testing.T, secrets []string) (*Config, error) {
	t.Helper()
	values := map[string]any{"dsn": "memory"}
	if secrets != nil {
		values[KeySecretsPagination] = secrets
	}
	return NewDefault(context.Background(), nil, logrusx.New("test", "today"),
		configx.WithValues(values))
}

func mustConfigWithPaginationSecrets(t *testing.T, secrets []string) *Config {
	t.Helper()
	c, err := configWithPaginationSecrets(t, secrets)
	require.NoError(t, err)
	return c
}

func TestPaginationEncryptionKeysFailsClosed(t *testing.T) {
	// Missing secret: config loads (migrate does not need it), but deriving
	// pagination keys fails closed, and Init refuses to serve.
	_, err := mustConfigWithPaginationSecrets(t, nil).PaginationEncryptionKeys()
	assert.Error(t, err, "missing secret must fail closed")

	// Empty list and short secret are rejected by schema validation at
	// config load, before any key derivation.
	_, err = configWithPaginationSecrets(t, []string{})
	assert.Error(t, err, "empty secret list must fail closed")

	_, err = configWithPaginationSecrets(t, []string{"short"})
	assert.Error(t, err, "short secret must fail closed")
}

func TestPaginationEncryptionKeysDerivesDeterministicKeys(t *testing.T) {
	keys, err := mustConfigWithPaginationSecrets(t,
		[]string{"a sufficiently long secret", "an older rotated secret"}).PaginationEncryptionKeys()
	require.NoError(t, err)
	require.Len(t, keys, 2)
	assert.NotEqual(t, keys[0], keys[1])
	assert.NotEqual(t, [32]byte{}, keys[0])

	again, err := mustConfigWithPaginationSecrets(t,
		[]string{"a sufficiently long secret"}).PaginationEncryptionKeys()
	require.NoError(t, err)
	assert.Equal(t, keys[0], again[0], "same secret must derive the same key across instances")
}
