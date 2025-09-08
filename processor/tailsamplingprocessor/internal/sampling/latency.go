// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sampling // import "github.com/open-telemetry/opentelemetry-collector-contrib/processor/tailsamplingprocessor/internal/sampling"

import (
	"context"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"
)

type latency struct {
	logger           *zap.Logger
	thresholdMs      int64
	upperThresholdMs int64
}

var (
	_ PolicyEvaluator          = (*latency)(nil)
	_ OptimizedPolicyEvaluator = (*latency)(nil)
)

// NewLatency creates a policy evaluator sampling traces with a duration greater than a configured threshold
func NewLatency(settings component.TelemetrySettings, thresholdMs, upperThresholdMs int64) PolicyEvaluator {
	return &latency{
		logger:           settings.Logger,
		thresholdMs:      thresholdMs,
		upperThresholdMs: upperThresholdMs,
	}
}

// Evaluate looks at the trace data and returns a corresponding SamplingDecision.
func (l *latency) Evaluate(_ context.Context, _ pcommon.TraceID, traceData *TraceData) (Decision, error) {
	l.logger.Debug("Evaluating spans in latency filter")

	traceData.Lock()
	defer traceData.Unlock()
	batches := traceData.ReceivedBatches

	var minTime pcommon.Timestamp
	var maxTime pcommon.Timestamp

	return hasSpanWithCondition(batches, func(span ptrace.Span) bool {
		if minTime == 0 || span.StartTimestamp() < minTime {
			minTime = span.StartTimestamp()
		}
		if maxTime == 0 || span.EndTimestamp() > maxTime {
			maxTime = span.EndTimestamp()
		}

		duration := maxTime.AsTime().Sub(minTime.AsTime())
		if l.upperThresholdMs == 0 {
			return duration.Milliseconds() >= l.thresholdMs
		}
		return (l.thresholdMs < duration.Milliseconds() && duration.Milliseconds() <= l.upperThresholdMs)
	}), nil
}

// EvaluateFromMetrics performs optimized latency evaluation using pre-extracted timing data.
// This eliminates the need to iterate through spans to find min/max timestamps.
func (l *latency) EvaluateFromMetrics(_ context.Context, _ pcommon.TraceID, metrics *TraceMetrics, _ *TraceData) (Decision, error) {
	l.logger.Debug("Evaluating spans in latency filter using pre-extracted metrics")

	// Use pre-calculated duration from metrics
	duration := metrics.TotalDuration

	if l.upperThresholdMs == 0 {
		if duration.Milliseconds() >= l.thresholdMs {
			return Sampled, nil
		}
	} else {
		if l.thresholdMs < duration.Milliseconds() && duration.Milliseconds() <= l.upperThresholdMs {
			return Sampled, nil
		}
	}

	return NotSampled, nil
}

// RequiresFullSpanAccess returns false since latency evaluation can work with pre-extracted metrics.
func (*latency) RequiresFullSpanAccess() bool {
	return false
}
