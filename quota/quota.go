// Package quota implements Chatwright Cloud's sell-at-the-limit gate: Check
// compares a space's current usage of a plans.Feature against its
// plans.Plan's numeric limit and returns either nil (allowed) or a
// *LimitError; Metadata builds the {feature, used, limit, plan} block a
// success-path response includes so a client can render the quiet counter
// even below the limit.
//
// This package enforces nothing on its own — a caller (e.g. the recordings
// package) calls Check before a Cloud-limited write and includes Metadata's
// output on every response. See this repo's README "Wire contract" section
// and chatwright/backstage strategy/pricing.md, "Proposed plans v1"
// (2026-07-24), "Sell-at-the-limit pattern".
package quota

import (
	"context"
	"fmt"

	"github.com/sneat-co/chatwright/plans"
)

// UpgradeURL is where every limit_reached response points a user to
// upgrade. Boundary rule (non-negotiable, see README.md): every limit
// message must also offer the free local path in the same breath — that
// copy lives at the call site (client UI), not in this wire payload, which
// only carries the structured facts a client needs to render both the gate
// and the counter.
const UpgradeURL = "https://chatwright.dev/pricing"

// LimitError is returned by Check when currentCount is at or over the
// plan's limit for feature. It carries every field the wire contract's 402
// body needs — see (*LimitError).Body.
type LimitError struct {
	Feature plans.Feature
	Used    int
	Limit   int
	Plan    plans.Plan
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("quota: %s limit reached for plan %s (%d/%d)", e.Feature, e.Plan, e.Used, e.Limit)
}

// Body is the exact wire shape a limit_reached response returns — see
// WriteLimitError and this repo's README "Wire contract" section.
func (e *LimitError) Body() map[string]any {
	return map[string]any{
		"code":       "limit_reached",
		"feature":    string(e.Feature),
		"used":       e.Used,
		"limit":      e.Limit,
		"plan":       string(e.Plan),
		"upgradeUrl": UpgradeURL,
	}
}

// Metadata is the {feature, used, limit, plan} block a success-path
// response includes so a client can render the sell-at-the-limit counter
// without a failed save attempt — see this repo's README "Wire contract"
// section. Limit is plans.Unlimited (-1) for a plan/feature pair with no
// cap; callers decide how to render that (e.g. omit the "of N" suffix).
type Metadata struct {
	Feature plans.Feature `json:"feature"`
	Used    int           `json:"used"`
	Limit   int           `json:"limit"`
	Plan    plans.Plan    `json:"plan"`
}

// Service checks feature usage against a space's plan.
type Service struct {
	resolver plans.PlanResolver
}

// NewService wires a quota Service over a PlanResolver.
func NewService(resolver plans.PlanResolver) *Service {
	return &Service{resolver: resolver}
}

// Check resolves spaceID's plan and compares currentCount (the count
// BEFORE the operation being gated, e.g. the number of recordings already
// saved) against feature's limit for that plan. Returns nil when the
// operation is allowed (currentCount < limit, or the plan's limit is
// plans.Unlimited); returns a *LimitError when currentCount is already at
// or over the limit.
//
// A (plan, feature) pair with no entry in plans.PlanQuotas fails closed
// (returns a *LimitError with Limit 0) rather than silently allowing an
// unconfigured feature through — a paid gate must never fail open.
func (s *Service) Check(ctx context.Context, spaceID string, feature plans.Feature, currentCount int) error {
	plan, err := s.resolver.Plan(ctx, spaceID)
	if err != nil {
		return fmt.Errorf("quota: resolve plan: %w", err)
	}
	limit, ok := plans.Quota(plan, feature)
	if !ok {
		return &LimitError{Feature: feature, Used: currentCount, Limit: 0, Plan: plan}
	}
	if limit == plans.Unlimited {
		return nil
	}
	if currentCount >= limit {
		return &LimitError{Feature: feature, Used: currentCount, Limit: limit, Plan: plan}
	}
	return nil
}

// Metadata resolves spaceID's plan and returns the quota metadata block for
// feature at currentCount, for inclusion in a normal (non-gated) response —
// e.g. after a successful save, or on every list response so a client can
// show the counter without attempting a write.
func (s *Service) Metadata(ctx context.Context, spaceID string, feature plans.Feature, currentCount int) (Metadata, error) {
	plan, err := s.resolver.Plan(ctx, spaceID)
	if err != nil {
		return Metadata{}, fmt.Errorf("quota: resolve plan: %w", err)
	}
	limit, _ := plans.Quota(plan, feature)
	return Metadata{Feature: feature, Used: currentCount, Limit: limit, Plan: plan}, nil
}
