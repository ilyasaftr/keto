// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package fetcher_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ory/x/fetcher"
)

func TestFetcherHTTPSizeLimit(t *testing.T) {
	serve := func(size int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(bytes.Repeat([]byte("a"), size))
		}))
	}

	t.Run("default limit rejects oversize remote file", func(t *testing.T) {
		srv := serve(int(fetcher.DefaultMaxHTTPBytes) + 1)
		defer srv.Close()

		_, err := fetcher.NewFetcher().FetchBytes(t.Context(), srv.URL)
		assert.ErrorIs(t, err, bytes.ErrTooLarge)
	})

	t.Run("default limit accepts file at the bound", func(t *testing.T) {
		srv := serve(int(fetcher.DefaultMaxHTTPBytes))
		defer srv.Close()

		b, err := fetcher.NewFetcher().FetchBytes(t.Context(), srv.URL)
		require.NoError(t, err)
		assert.Len(t, b, int(fetcher.DefaultMaxHTTPBytes))
	})

	t.Run("explicit smaller limit is honored", func(t *testing.T) {
		srv := serve(1024)
		defer srv.Close()

		_, err := fetcher.NewFetcher(fetcher.WithMaxHTTPMaxBytes(512)).FetchBytes(t.Context(), srv.URL)
		assert.ErrorIs(t, err, bytes.ErrTooLarge)
	})
}
