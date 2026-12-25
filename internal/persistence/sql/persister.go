// Copyright © 2023 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package sql

import (
	"context"
	"database/sql"
	"embed"

	"github.com/gofrs/uuid"
	"github.com/ilyasaftr/pop/v6"
	"github.com/ory/x/contextx"
	"github.com/ory/x/logrusx"
	"github.com/ory/x/otelx"
	"github.com/ory/x/popx"

	"github.com/ory/keto/internal/driver/config"
	"github.com/ory/keto/internal/persistence"
)

type (
	Persister struct {
		conn *pop.Connection
		d    dependencies
		nid  uuid.UUID
	}
	dependencies interface {
		logrusx.Provider
		otelx.Provider
		contextx.Provider
		config.Provider

		PopConnection(ctx context.Context) (*pop.Connection, error)
		MapperNamespace(ctx context.Context) uuid.UUID
		NewShardID() uuid.UUID
	}
)

var (
	//go:embed migrations/sql/*.sql
	Migrations embed.FS

	_ persistence.Persister = &Persister{}
)

func NewPersister(ctx context.Context, reg dependencies, nid uuid.UUID) (*Persister, error) {
	conn, err := reg.PopConnection(ctx)
	if err != nil {
		return nil, err
	}

	return &Persister{
		d:    reg,
		nid:  nid,
		conn: conn,
	}, nil
}

func (p *Persister) Connection(ctx context.Context) *pop.Connection {
	return popx.GetConnection(ctx, p.conn.WithContext(ctx))
}

func (p *Persister) queryWithNetwork(ctx context.Context) *pop.Query {
	return p.Connection(ctx).Where("nid = ?", p.NetworkID(ctx))
}

func (p *Persister) Transaction(ctx context.Context, f func(ctx context.Context) error) error {
	return popx.Transaction(ctx, p.conn.WithContext(ctx), func(ctx context.Context, _ *pop.Connection) error { return f(ctx) })
}

func (p *Persister) WithLatestSnapshot(ctx context.Context, f func(ctx context.Context) error) error {
	conn := p.conn.WithContext(ctx)

	// Reuse an existing transaction rather than nesting.
	if popx.GetConnection(ctx, conn).TX != nil {
		return f(ctx)
	}

	// REPEATABLE READ pins a consistent snapshot so all queries in the check see
	// the same database state. ReadOnly enforces read-only at the DB level.
	// CockroachDB promotes that level to SERIALIZABLE; SQLite ignores
	// the isolation level entirely.
	return popx.TransactionWithOptions(ctx, conn, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	}, func(ctx context.Context, _ *pop.Connection) error {
		return f(ctx)
	})
}

func (p *Persister) NetworkID(ctx context.Context) uuid.UUID {
	return p.d.Contextualizer().Network(ctx, p.nid)
}

func (p *Persister) SetNetwork(nid uuid.UUID) {
	p.nid = nid
}
