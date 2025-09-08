// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sampling // import "github.com/open-telemetry/opentelemetry-collector-contrib/processor/tailsamplingprocessor/internal/sampling"

import (
	"context"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.uber.org/zap"
)

type alwaysSample struct {
	logger *zap.Logger
}

var (
	_ PolicyEvaluator          = (*alwaysSample)(nil)
	_ OptimizedPolicyEvaluator = (*alwaysSample)(nil)
)

// NewAlwaysSample creates a policy evaluator the samples all traces.
func NewAlwaysSample(settings component.TelemetrySettings) PolicyEvaluator {
	return &alwaysSample{
		logger: settings.Logger,
	}
}

// Evaluate looks at the trace data and returns a corresponding SamplingDecision.
func (as *alwaysSample) Evaluate(context.Context, pcommon.TraceID, *TraceData) (Decision, error) {
	as.logger.Debug("Evaluating spans in always-sample filter")
	return Sampled, nil
}

// EvaluateFromMetrics performs optimized evaluation - always samples without needing any data.
func (as *alwaysSample) EvaluateFromMetrics(context.Context, pcommon.TraceID, *TraceMetrics, *TraceData) (Decision, error) {
	as.logger.Debug("Evaluating spans in always-sample filter using pre-extracted metrics")
	return Sampled, nil
}

// RequiresFullSpanAccess returns false since always-sample doesn't need any trace data.
func (*alwaysSample) RequiresFullSpanAccess() bool {
	return false
}
