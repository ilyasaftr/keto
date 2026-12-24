// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package check

import (
	"context"
	"fmt"
	"sync"

	"github.com/ory/keto/internal/relationtuple"
)

// Resolution state tracks sub-checks within a single top-level check so that
// converging branches resolve once instead of suppressing each other.
//
// The previous engine kept a global visited set of subject sets: the first
// branch to claim a group suppressed every later branch reaching the same
// group, even when the later branch had more remaining depth (false deny /
// max_depth_exceeded) or sat under a negation (allow-unless-denied granting
// a denied subject). Resolution state replaces that with depth-aware
// memoization of completed sub-checks plus active-path cycle detection:
//
//   - A completed sub-check is reused when it was resolved with at least as
//     much remaining depth as the new request, or when it found membership
//     (membership does not depend on depth). A non-member or limited result
//     resolved with less depth is re-run when a branch arrives with more.
//   - Re-entering a sub-check that is still active on the current path is a
//     cycle. Under the same polarity it contributes NotMember (a loop grants
//     nothing by itself). Under inverted polarity it is a negation cycle and
//     reports LimitationNegationCycle, so other grant paths can still answer
//     instead of the check recursing until the call budget or stack ends it.
type resolutionState struct {
	mu     sync.Mutex
	done   map[ResolutionKey]resolutionEntry
	active []activeResolution // stack of sub-checks on the current path
}

type activeResolution struct {
	key      ResolutionKey
	inverted bool
}

type resolutionEntry struct {
	result    Result
	restDepth int
}

// ResolutionKey identifies one sub-check: the tuple being checked and whether
// the direct-membership step is skipped, which changes the answer.
type ResolutionKey struct {
	tuple      string
	skipDirect bool
}

func NewResolutionKey(tuple *relationtuple.RelationTuple, skipDirect bool) ResolutionKey {
	subjectType := ""
	if tuple != nil && tuple.Subject != nil {
		subjectType = fmt.Sprintf("%T", tuple.Subject)
	}
	return ResolutionKey{tuple: tuple.String() + "@" + subjectType, skipDirect: skipDirect}
}

type resolutionContextKey struct{}
type polarityContextKey struct{}

// NewResolutionContext returns a context carrying fresh resolution state for
// one top-level check. State is never shared across top-level checks, so
// batch checks and concurrent requests cannot see each other's results.
func NewResolutionContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, resolutionContextKey{}, &resolutionState{
		done: make(map[ResolutionKey]resolutionEntry),
	})
}

// WithInvertedPolarity flips the negation polarity carried in ctx. InvertStep
// applies it to its child so cycle detection can tell a plain loop from a
// negation cycle.
func WithInvertedPolarity(ctx context.Context) context.Context {
	inverted, _ := ctx.Value(polarityContextKey{}).(bool)
	return context.WithValue(ctx, polarityContextKey{}, !inverted)
}

// BeginResolution registers a sub-check. If the sub-check is already resolved
// or is a cycle on the current path, it returns the result to use and a nil
// finish function. Otherwise the caller must run the sub-check with the
// returned context and call finish with its result.
func BeginResolution(ctx context.Context, key ResolutionKey, restDepth int) (context.Context, *Result, func(Result)) {
	state, ok := ctx.Value(resolutionContextKey{}).(*resolutionState)
	if !ok {
		ctx = NewResolutionContext(ctx)
		state = ctx.Value(resolutionContextKey{}).(*resolutionState)
	}
	inverted, _ := ctx.Value(polarityContextKey{}).(bool)

	state.mu.Lock()
	for i, active := range state.active {
		if active.key != key {
			continue
		}
		// A cycle that passes through a negation anywhere on the path
		// (self-negating or mutually negating permits) has no determinate
		// answer; a plain positive loop grants nothing by itself.
		negated := active.inverted != inverted
		for _, between := range state.active[i:] {
			if between.inverted != active.inverted {
				negated = true
			}
		}
		state.mu.Unlock()
		if negated {
			return ctx, &Result{Membership: MembershipUnknown, Limitation: LimitationNegationCycle, LimitationKey: &key}, nil
		}
		return ctx, &ResultNotMember, nil
	}
	if entry, done := state.done[key]; done &&
		(entry.result.Membership == IsMember || entry.restDepth >= restDepth) {
		state.mu.Unlock()
		return ctx, &entry.result, nil
	}
	state.active = append(state.active, activeResolution{key: key, inverted: inverted})
	state.mu.Unlock()

	finish := func(result Result) {
		state.mu.Lock()
		defer state.mu.Unlock()
		for i := len(state.active) - 1; i >= 0; i-- {
			if state.active[i].key == key {
				state.active = append(state.active[:i], state.active[i+1:]...)
				break
			}
		}
		if result.Err != nil {
			return
		}
		if entry, done := state.done[key]; done &&
			entry.result.Membership == IsMember && result.Membership != IsMember {
			return
		}
		state.done[key] = resolutionEntry{result: result, restDepth: restDepth}
	}
	return ctx, nil, finish
}

// ResolvedResult returns the completed result for key if it was resolved
// decisively (member or not member) during this check.
func ResolvedResult(ctx context.Context, key *ResolutionKey) (Result, bool) {
	if key == nil {
		return Result{}, false
	}
	state, ok := ctx.Value(resolutionContextKey{}).(*resolutionState)
	if !ok {
		return Result{}, false
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	entry, done := state.done[*key]
	if !done || entry.result.Membership == MembershipUnknown {
		return Result{}, false
	}
	return entry.result, true
}
