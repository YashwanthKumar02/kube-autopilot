package controller

import (
	"context"
	"fmt"
	"math"
	"time"

	promv1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"
)

// PrometheusBudget reads the error budget from the recording rule sloRules creates.
type PrometheusBudget struct {
	API promv1.API
}

func (p PrometheusBudget) ErrorBudgetRemaining(ctx context.Context, namespace, service string) (float64, bool, error) {
	query := fmt.Sprintf(`autopilot:error_budget_remaining:ratio{namespace=%q,service=%q}`, namespace, service)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result, _, err := p.API.Query(ctx, query, time.Now())
	if err != nil {
		return 0, false, err
	}
	vec, ok := result.(model.Vector)
	if !ok || len(vec) == 0 || math.IsNaN(float64(vec[0].Value)) {
		return 0, false, nil // no traffic yet
	}
	return float64(vec[0].Value), true, nil
}
