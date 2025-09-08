// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sampling // import "github.com/open-telemetry/opentelemetry-collector-contrib/processor/tailsamplingprocessor/internal/sampling"

import (
	"context"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.uber.org/zap"
)

type spanCount struct {
	logger   *zap.Logger
	minSpans int32
	maxSpans int32
}

var (
	_ PolicyEvaluator          = (*spanCount)(nil)
	_ OptimizedPolicyEvaluator = (*spanCount)(nil)
)

// NewSpanCount creates a policy evaluator sampling traces with more than one span per trace
func NewSpanCount(settings component.TelemetrySettings, minSpans, maxSpans int32) PolicyEvaluator {
	return &spanCount{
		logger:   settings.Logger,
		minSpans: minSpans,
		maxSpans: maxSpans,
	}
}

// Evaluate looks at the trace data and returns a corresponding SamplingDecision.
func (c *spanCount) Evaluate(_ context.Context, _ pcommon.TraceID, traceData *TraceData) (Decision, error) {
	c.logger.Debug("Evaluating spans counts in filter")

	spanCount := int(traceData.SpanCount.Load())
	switch {
	case c.maxSpans == 0 && spanCount >= int(c.minSpans):
		return Sampled, nil
	case spanCount >= int(c.minSpans) && spanCount <= int(c.maxSpans):
		return Sampled, nil
	default:
		return NotSampled, nil
	}
}

// EvaluateFromMetrics performs optimized span count evaluation using pre-extracted count data.
// This eliminates the need to access trace data since count is already available in metrics.
func (c *spanCount) EvaluateFromMetrics(_ context.Context, _ pcommon.TraceID, metrics *TraceMetrics, _ *TraceData) (Decision, error) {
	c.logger.Debug("Evaluating spans counts in filter using pre-extracted metrics")

	spanCount := int(metrics.SpanCount)
	switch {
	case c.maxSpans == 0 && spanCount >= int(c.minSpans):
		return Sampled, nil
	case spanCount >= int(c.minSpans) && spanCount <= int(c.maxSpans):
		return Sampled, nil
	default:
		return NotSampled, nil
	}
}

// RequiresFullSpanAccess returns false since span count evaluation can work with pre-extracted metrics.
func (*spanCount) RequiresFullSpanAccess() bool {
	return false
}
