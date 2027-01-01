package service

import (
	"context"
	"errors"
	"fmt"
)

// ErrSmartRoutePoolPolicyDenied distinguishes an all-profit-veto snapshot from
// a transient outage. The public protocol and the native no-account diagnostic
// (including errors.Is(err, ErrNoAvailableAccounts)) must remain unchanged.
var ErrSmartRoutePoolPolicyDenied = errors.New("smart route: every account rejected by profit control")

type smartRoutePoolPolicyError struct{ error }

func (e smartRoutePoolPolicyError) Unwrap() error { return e.error }
func (e smartRoutePoolPolicyError) Is(target error) bool {
	return target == ErrSmartRoutePoolPolicyDenied
}

// Only a complete, non-empty snapshot is conclusive. Never infer denial from
// the error text, individual account decisions, or a partial/mixed pool.
func smartRoutePoolError(ctx context.Context, err error, total, denied int) error {
	if total > 0 && total == denied && isSmartRouteRequest(ctx) {
		return smartRoutePoolPolicyError{err}
	}
	return err
}

func (s openAISelectionFilterStats) emptyPoolError(ctx context.Context, model string, compactBlocked bool) error {
	err := noAvailableOpenAISelectionError(model, compactBlocked, s.summary(""))
	denied := s.reasons[openAIProfitFilterReasonThreshold] + s.reasons[openAIProfitFilterReasonInvalidAccountRate]
	return smartRoutePoolError(ctx, err, s.pool, denied)
}

func (s selectionFailureStats) emptyPoolError(ctx context.Context, model string) error {
	err := ErrNoAvailableAccounts
	if model != "" {
		err = fmt.Errorf("%w supporting model: %s (%s)", ErrNoAvailableAccounts, model, summarizeSelectionFailureStats(s))
	}
	return smartRoutePoolError(ctx, err, s.Total, s.ProfitThreshold+s.ProfitInvalidRate)
}
