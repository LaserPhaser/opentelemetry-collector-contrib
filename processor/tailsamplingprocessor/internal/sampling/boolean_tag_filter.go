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

type booleanAttributeFilter struct {
	key         string
	value       bool
	logger      *zap.Logger
	invertMatch bool
}

var (
	_ PolicyEvaluator          = (*booleanAttributeFilter)(nil)
	_ OptimizedPolicyEvaluator = (*booleanAttributeFilter)(nil)
)

// NewBooleanAttributeFilter creates a policy evaluator that samples all traces with
// the given attribute that match the supplied boolean value.
func NewBooleanAttributeFilter(settings component.TelemetrySettings, key string, value, invertMatch bool) PolicyEvaluator {
	return &booleanAttributeFilter{
		key:         key,
		value:       value,
		logger:      settings.Logger,
		invertMatch: invertMatch,
	}
}

// Evaluate looks at the trace data and returns a corresponding SamplingDecision.
func (baf *booleanAttributeFilter) Evaluate(_ context.Context, _ pcommon.TraceID, trace *TraceData) (Decision, error) {
	trace.Lock()
	defer trace.Unlock()
	batches := trace.ReceivedBatches

	if baf.invertMatch {
		return invertHasResourceOrSpanWithCondition(
			batches,
			func(resource pcommon.Resource) bool {
				if v, ok := resource.Attributes().Get(baf.key); ok {
					value := v.Bool()
					return value != baf.value
				}
				return true
			},
			func(span ptrace.Span) bool {
				if v, ok := span.Attributes().Get(baf.key); ok {
					value := v.Bool()
					return value != baf.value
				}
				return true
			},
		), nil
	}
	return hasResourceOrSpanWithCondition(
		batches,
		func(resource pcommon.Resource) bool {
			if v, ok := resource.Attributes().Get(baf.key); ok {
				value := v.Bool()
				return value == baf.value
			}
			return false
		},
		func(span ptrace.Span) bool {
			if v, ok := span.Attributes().Get(baf.key); ok {
				value := v.Bool()
				return value == baf.value
			}
			return false
		}), nil
}

// EvaluateFromMetrics performs optimized boolean attribute evaluation using pre-extracted attribute data.
// This eliminates the need to iterate through spans to check boolean attributes.
func (baf *booleanAttributeFilter) EvaluateFromMetrics(_ context.Context, _ pcommon.TraceID, metrics *TraceMetrics, _ *TraceData) (Decision, error) {
	baf.logger.Debug("Evaluating spans in boolean-tag filter using pre-extracted metrics")

	// Check resource attributes first
	if values, exists := metrics.BooleanResourceAttributes[baf.key]; exists {
		for _, value := range values {
			matches := value == baf.value
			if baf.invertMatch {
				if matches {
					return NotSampled, nil // Invert: if we find a match, we don't sample
				}
			} else {
				if matches {
					return Sampled, nil // Normal: if we find a match, we sample
				}
			}
		}
	}

	// Check span attributes
	if values, exists := metrics.BooleanSpanAttributes[baf.key]; exists {
		for _, value := range values {
			matches := value == baf.value
			if baf.invertMatch {
				if matches {
					return NotSampled, nil // Invert: if we find a match, we don't sample
				}
			} else {
				if matches {
					return Sampled, nil // Normal: if we find a match, we sample
				}
			}
		}
	}

	// For invert match, if we didn't find any matches, we sample
	if baf.invertMatch {
		return Sampled, nil
	}

	return NotSampled, nil
}

// RequiresFullSpanAccess returns false since boolean attribute evaluation can work with pre-extracted metrics.
func (*booleanAttributeFilter) RequiresFullSpanAccess() bool {
	return false
}
