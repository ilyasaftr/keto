// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package check_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ory/keto/internal/check"
	"github.com/ory/keto/internal/driver"
	"github.com/ory/keto/internal/driver/config"
	"github.com/ory/keto/internal/testhelpers"
)

// Diamond: doc viewers converge on Group:shared through a long branch
// (long -> l1 -> l2 -> shared) and a short branch (short -> shared).
// Below shared the chain continues shared -> mid -> leaf -> User:alice.
// At depth 5 the long branch reaches shared with only 1 depth left and
// cannot resolve it, while the short branch reaches shared with 3 left
// and can. The long branch claiming shared first must not suppress the
// short branch (upstream v26.3.13 converging-branch false deny).
var convergingDiamond = testhelpers.Scenario{
	Name:           "Converging diamond",
	OrderedShardID: true,
	Opl: `
		class User implements Namespace {}
		class Group implements Namespace {
			related: {
				members: (User | SubjectSet<Group, "members">)[]
			}
		}
		class Doc implements Namespace {
			related: {
				viewer: SubjectSet<Group, "members">[]
			}
		}
	`,
	InputTuples: []string{
		// Long branch first so it claims Group:shared before the short branch.
		"Doc:doc#viewer@Group:long#members",
		"Doc:doc#viewer@Group:short#members",
		"Group:long#members@Group:l1#members",
		"Group:l1#members@Group:l2#members",
		"Group:l2#members@Group:shared#members",
		"Group:short#members@Group:shared#members",
		"Group:shared#members@Group:mid#members",
		"Group:mid#members@Group:leaf#members",
		"Group:leaf#members@User:alice",
	},
}

// Allow-unless-denied where allow and deny converge on the same group.
// Mallory is in the group, so she is both allowed and denied; the deny
// branch must not be dropped as already-seen after the allow branch
// expanded the group (upstream v26.3.13 negation grant bug).
var convergingDeny = testhelpers.Scenario{
	Name: "Converging allow/deny",
	Opl: `
		class User implements Namespace {}
		class Group implements Namespace {
			related: {
				members: User[]
			}
		}
		class Doc implements Namespace {
			related: {
				allow: SubjectSet<Group, "members">[]
				deny: SubjectSet<Group, "members">[]
			}
			permits = {
				access: (ctx: Context) => this.related.allow.includes(ctx.subject) && !this.related.deny.includes(ctx.subject)
			}
		}
	`,
	InputTuples: []string{
		"Doc:doc#allow@Group:g#members",
		"Doc:doc#deny@Group:g#members",
		"Group:g#members@User:mallory",
		"Group:g#members@User:alice",
	},
}

// Self-negating permit with an independent grant path. The negation cycle
// must be reported as a limitation, not hang or crash, and the grant path
// must still answer (upstream v26.3.13).
var selfNegating = testhelpers.Scenario{
	Name: "Self-negating permit",
	Opl: `
		class User implements Namespace {}
		class Doc implements Namespace {
			related: {
				allow: User[]
			}
			permits = {
				access: (ctx: Context) => this.related.allow.includes(ctx.subject) || !this.permits.access(ctx)
			}
		}
	`,
	InputTuples: []string{
		"Doc:doc#allow@User:alice",
	},
}

func TestCheckConvergingBranches(t *testing.T) {
	t.Run("diamond: short branch resolves after long branch exhausts depth", func(t *testing.T) {
		convergingDiamond.Run(t, func(t *testing.T, reg driver.Registry) {
			e := check.NewEngine(reg)
			ctx := t.Context()
			// The global cap (default 5) would clamp the depth-6 check below.
			require.NoError(t, reg.Config(ctx).Set(config.KeyLimitMaxReadDepth, 10))

			res := e.CheckRelationTuple(ctx, testhelpers.TupleFromString(t, "Doc:doc#viewer@User:alice"), 5)
			require.NoError(t, res.Err)
			assert.Equal(t, check.IsMember, res.Membership,
				"converging branch with more remaining depth must not be suppressed")
			assert.Empty(t, res.Limitation)

			// At depth 6 the short branch fully resolves the shared subtree
			// for a non-member, so the long branch's depth limitation must
			// not leave the check indeterminate.
			res = e.CheckRelationTuple(ctx, testhelpers.TupleFromString(t, "Doc:doc#viewer@User:bob"), 6)
			require.NoError(t, res.Err)
			assert.Equal(t, check.NotMember, res.Membership)
			assert.Empty(t, res.Limitation)
		})
	})

	t.Run("loop: circular groups terminate with plain deny", func(t *testing.T) {
		loop := testhelpers.Scenario{
			Name: "Circular groups",
			Opl: `
				class User implements Namespace {}
				class Group implements Namespace {
					related: {
						members: (User | SubjectSet<Group, "members">)[]
					}
				}
				class Doc implements Namespace {
					related: {
						viewer: SubjectSet<Group, "members">[]
					}
				}
			`,
			InputTuples: []string{
				"Doc:doc#viewer@Group:a#members",
				"Group:a#members@Group:b#members",
				"Group:b#members@Group:a#members",
				"Group:b#members@User:alice",
			},
		}
		loop.Run(t, func(t *testing.T, reg driver.Registry) {
			e := check.NewEngine(reg)
			ctx := t.Context()

			res := e.CheckRelationTuple(ctx, testhelpers.TupleFromString(t, "Doc:doc#viewer@User:bob"), 10)
			require.NoError(t, res.Err)
			assert.Equal(t, check.NotMember, res.Membership)
			assert.Empty(t, res.Limitation, "a recognized loop is a deny, not a depth limitation")

			res = e.CheckRelationTuple(ctx, testhelpers.TupleFromString(t, "Doc:doc#viewer@User:alice"), 10)
			require.NoError(t, res.Err)
			assert.Equal(t, check.IsMember, res.Membership)
		})
	})

	t.Run("negation: deny branch converging on allow group still denies", func(t *testing.T) {
		convergingDeny.Run(t, func(t *testing.T, reg driver.Registry) {
			e := check.NewEngine(reg)
			ctx := t.Context()

			res := e.CheckRelationTuple(ctx, testhelpers.TupleFromString(t, "Doc:doc#access@User:mallory"), 10)
			require.NoError(t, res.Err)
			assert.Equal(t, check.NotMember, res.Membership,
				"subject on the deny list must not be granted because the deny branch was already seen")
		})
	})

	t.Run("negation cycle: limitation reported, grant path still answers", func(t *testing.T) {
		selfNegating.Run(t, func(t *testing.T, reg driver.Registry) {
			e := check.NewEngine(reg)
			ctx := t.Context()

			res := e.CheckRelationTuple(ctx, testhelpers.TupleFromString(t, "Doc:doc#access@User:alice"), 10)
			require.NoError(t, res.Err)
			assert.Equal(t, check.IsMember, res.Membership)

			res = e.CheckRelationTuple(ctx, testhelpers.TupleFromString(t, "Doc:doc#access@User:bob"), 10)
			require.NoError(t, res.Err)
			assert.Equal(t, check.MembershipUnknown, res.Membership)
			assert.Equal(t, check.LimitationKind("negation_cycle"), res.Limitation)
		})
	})
}
