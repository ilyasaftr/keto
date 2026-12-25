// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package sql_test

import (
	"fmt"
	"testing"

	"github.com/gofrs/uuid"
	keysetpagination "github.com/ory/x/pagination/keysetpagination_v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ory/keto/internal/driver"
	"github.com/ory/keto/internal/persistence"
	"github.com/ory/keto/internal/relationtuple"
	"github.com/ory/keto/internal/x/dbx"
)

func paginationUUID(n int) uuid.UUID {
	return uuid.Must(uuid.FromString(fmt.Sprintf("00000000-0000-0000-0000-%012d", n)))
}

func tupleLabel(rt *relationtuple.RelationTuple) string {
	switch s := rt.Subject.(type) {
	case *relationtuple.SubjectID:
		return fmt.Sprintf("%s:%s#%s@%s", rt.Namespace, rt.Object, rt.Relation, s.ID)
	case *relationtuple.SubjectSet:
		return fmt.Sprintf("%s:%s#%s@%s:%s#%s", rt.Namespace, rt.Object, rt.Relation, s.Namespace, s.Object, s.Relation)
	default:
		return fmt.Sprintf("%s:%s#%s@?", rt.Namespace, rt.Object, rt.Relation)
	}
}

func tupleLabels(rts []*relationtuple.RelationTuple) []string {
	labels := make([]string, len(rts))
	for i, rt := range rts {
		labels[i] = tupleLabel(rt)
	}
	return labels
}

func walkPages(t *testing.T, p persistence.Persister, query *relationtuple.RelationQuery, pageSize int) []*relationtuple.RelationTuple {
	t.Helper()
	var all []*relationtuple.RelationTuple
	nextPage, err := keysetpagination.NewPaginator(keysetpagination.WithSize(pageSize))
	require.NoError(t, err)
	for range 100 {
		page, np, err := p.GetRelationTuples(t.Context(), query, nextPage.ToOptions()...)
		require.NoError(t, err)
		if !np.IsLast() {
			require.Len(t, page, pageSize)
		}
		all = append(all, page...)
		nextPage = np
		if nextPage.IsLast() {
			return all
		}
	}
	t.Fatal("pagination did not terminate")
	return nil
}

func TestRelationTupleListingOrderAndPagination(t *testing.T) {
	t.Parallel()

	reg := driver.NewTestRegistry(t, dbx.GetSqlite(t))
	require.NoError(t, reg.MigrateUp(t.Context()))
	p := reg.Persister()

	o1, o2 := paginationUUID(101), paginationUUID(102)
	s1, s2 := paginationUUID(201), paginationUUID(202)
	g1, g2 := paginationUUID(301), paginationUUID(302)

	id := func(ns string, obj uuid.UUID, rel string, sub uuid.UUID) *relationtuple.RelationTuple {
		return &relationtuple.RelationTuple{Namespace: ns, Object: obj, Relation: rel, Subject: &relationtuple.SubjectID{ID: sub}}
	}
	set := func(ns string, obj uuid.UUID, rel string, setObj uuid.UUID) *relationtuple.RelationTuple {
		return &relationtuple.RelationTuple{Namespace: ns, Object: obj, Relation: rel, Subject: &relationtuple.SubjectSet{Namespace: "Group", Object: setObj, Relation: "member"}}
	}

	// Inserted out of order, including an exact duplicate tuple.
	tuples := []*relationtuple.RelationTuple{
		id("Doc", o2, "viewer", s1),
		set("Doc", o1, "viewer", g2),
		id("Doc", o1, "viewer", s2),
		id("Doc", o1, "editor", s1),
		set("Doc", o1, "viewer", g1),
		id("Doc", o1, "viewer", s1),
		id("Comment", o1, "viewer", s1),
		set("Doc", o2, "editor", g1),
		set("Doc", o1, "viewer", g1), // exact duplicate
		set("Comment", o1, "editor", g1),
	}
	require.NoError(t, p.WriteRelationTuples(t.Context(), tuples...))

	label := func(ns string, obj uuid.UUID, rel, subject string) string {
		return fmt.Sprintf("%s:%s#%s@%s", ns, obj, rel, subject)
	}
	setLabel := func(obj uuid.UUID) string { return fmt.Sprintf("Group:%s#member", obj) }

	// Forward order: namespace, object, relation, then subject-set tuples
	// before subject-ID tuples within a group, each sorted by subject.
	expectedForward := []string{
		label("Comment", o1, "editor", setLabel(g1)),
		label("Comment", o1, "viewer", s1.String()),
		label("Doc", o1, "editor", s1.String()),
		label("Doc", o1, "viewer", setLabel(g1)),
		label("Doc", o1, "viewer", setLabel(g1)),
		label("Doc", o1, "viewer", setLabel(g2)),
		label("Doc", o1, "viewer", s1.String()),
		label("Doc", o1, "viewer", s2.String()),
		label("Doc", o2, "editor", setLabel(g1)),
		label("Doc", o2, "viewer", s1.String()),
	}

	for _, tc := range []struct {
		name     string
		query    *relationtuple.RelationQuery
		expected []string
	}{
		{
			name:     "unfiltered",
			query:    &relationtuple.RelationQuery{},
			expected: expectedForward,
		},
		{
			name:     "namespace",
			query:    &relationtuple.RelationQuery{Namespace: new("Doc")},
			expected: expectedForward[2:],
		},
		{
			name:  "object only",
			query: &relationtuple.RelationQuery{Object: &o1},
			expected: []string{
				label("Comment", o1, "editor", setLabel(g1)),
				label("Comment", o1, "viewer", s1.String()),
				label("Doc", o1, "editor", s1.String()),
				label("Doc", o1, "viewer", setLabel(g1)),
				label("Doc", o1, "viewer", setLabel(g1)),
				label("Doc", o1, "viewer", setLabel(g2)),
				label("Doc", o1, "viewer", s1.String()),
				label("Doc", o1, "viewer", s2.String()),
			},
		},
		{
			name:  "relation only",
			query: &relationtuple.RelationQuery{Relation: new("viewer")},
			expected: []string{
				label("Comment", o1, "viewer", s1.String()),
				label("Doc", o1, "viewer", setLabel(g1)),
				label("Doc", o1, "viewer", setLabel(g1)),
				label("Doc", o1, "viewer", setLabel(g2)),
				label("Doc", o1, "viewer", s1.String()),
				label("Doc", o1, "viewer", s2.String()),
				label("Doc", o2, "viewer", s1.String()),
			},
		},
		{
			// Subject-filtered order: relation, namespace, object.
			name:  "subject id",
			query: &relationtuple.RelationQuery{Subject: &relationtuple.SubjectID{ID: s1}},
			expected: []string{
				label("Doc", o1, "editor", s1.String()),
				label("Comment", o1, "viewer", s1.String()),
				label("Doc", o1, "viewer", s1.String()),
				label("Doc", o2, "viewer", s1.String()),
			},
		},
		{
			name:  "subject set",
			query: &relationtuple.RelationQuery{Subject: &relationtuple.SubjectSet{Namespace: "Group", Object: g1, Relation: "member"}},
			expected: []string{
				label("Comment", o1, "editor", setLabel(g1)),
				label("Doc", o2, "editor", setLabel(g1)),
				label("Doc", o1, "viewer", setLabel(g1)),
				label("Doc", o1, "viewer", setLabel(g1)),
			},
		},
		{
			name:  "namespace and subject id",
			query: &relationtuple.RelationQuery{Namespace: new("Doc"), Subject: &relationtuple.SubjectID{ID: s1}},
			expected: []string{
				label("Doc", o1, "editor", s1.String()),
				label("Doc", o1, "viewer", s1.String()),
				label("Doc", o2, "viewer", s1.String()),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			full, next, err := p.GetRelationTuples(t.Context(), tc.query, keysetpagination.WithSize(500))
			require.NoError(t, err)
			require.True(t, next.IsLast())
			assert.Equal(t, tc.expected, tupleLabels(full))

			for _, pageSize := range []int{1, 2, 3} {
				walked := walkPages(t, p, tc.query, pageSize)
				assert.Equal(t, tc.expected, tupleLabels(walked), "page size %d", pageSize)
			}
		})
	}

	t.Run("page token from the other order is rejected", func(t *testing.T) {
		_, forwardNext, err := p.GetRelationTuples(t.Context(), &relationtuple.RelationQuery{}, keysetpagination.WithSize(2))
		require.NoError(t, err)
		require.False(t, forwardNext.IsLast())

		_, _, err = p.GetRelationTuples(t.Context(),
			&relationtuple.RelationQuery{Subject: &relationtuple.SubjectID{ID: s1}},
			forwardNext.ToOptions()...)
		assert.Error(t, err)

		_, reverseNext, err := p.GetRelationTuples(t.Context(),
			&relationtuple.RelationQuery{Subject: &relationtuple.SubjectID{ID: s1}},
			keysetpagination.WithSize(2))
		require.NoError(t, err)
		require.False(t, reverseNext.IsLast())

		_, _, err = p.GetRelationTuples(t.Context(), &relationtuple.RelationQuery{}, reverseNext.ToOptions()...)
		assert.Error(t, err)
	})
}
