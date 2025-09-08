// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sampling // import "github.com/open-telemetry/opentelemetry-collector-contrib/processor/tailsamplingprocessor/internal/sampling"

import (
	"context"
	"math"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"
)

type numericAttributeFilter struct {
	key         string
	minValue    *int64
	maxValue    *int64
	logger      *zap.Logger
	invertMatch bool
}

var (
	_ PolicyEvaluator          = (*numericAttributeFilter)(nil)
	_ OptimizedPolicyEvaluator = (*numericAttributeFilter)(nil)
)

// NewNumericAttributeFilter creates a policy evaluator that samples all traces with
// the given attribute in the given numeric range. If minValue is nil, it will use math.MinInt64.
// If maxValue is nil, it will use math.MaxInt64. At least one of minValue or maxValue must be set.
func NewNumericAttributeFilter(settings component.TelemetrySettings, key string, minValue, maxValue *int64, invertMatch bool) PolicyEvaluator {
	if minValue == nil && maxValue == nil {
		settings.Logger.Error("At least one of minValue or maxValue must be set")
		return nil
	}
	return &numericAttributeFilter{
		key:         key,
		minValue:    minValue,
		maxValue:    maxValue,
		logger:      settings.Logger,
		invertMatch: invertMatch,
	}
}

// Evaluate looks at the trace data and returns a corresponding SamplingDecision.
func (naf *numericAttributeFilter) Evaluate(_ context.Context, _ pcommon.TraceID, trace *TraceData) (Decision, error) {
	trace.Lock()
	defer trace.Unlock()
	batches := trace.ReceivedBatches

	// Get the effective min/max values
	minVal := int64(math.MinInt64)
	if naf.minValue != nil {
		minVal = *naf.minValue
	}
	maxVal := int64(math.MaxInt64)
	if naf.maxValue != nil {
		maxVal = *naf.maxValue
	}

	if naf.invertMatch {
		return invertHasResourceOrSpanWithCondition(
			batches,
			func(resource pcommon.Resource) bool {
				if v, ok := resource.Attributes().Get(naf.key); ok {
					value := v.Int()
					if value >= minVal && value <= maxVal {
						return false
					}
				}
				return true
			},
			func(span ptrace.Span) bool {
				if v, ok := span.Attributes().Get(naf.key); ok {
					value := v.Int()
					if value >= minVal && value <= maxVal {
						return false
					}
				}
				return true
			},
		), nil
	}
	return hasResourceOrSpanWithCondition(
		batches,
		func(resource pcommon.Resource) bool {
			if v, ok := resource.Attributes().Get(naf.key); ok {
				value := v.Int()
				if value >= minVal && value <= maxVal {
					return true
				}
			}
			return false
		},
		func(span ptrace.Span) bool {
			if v, ok := span.Attributes().Get(naf.key); ok {
				value := v.Int()
				if value >= minVal && value <= maxVal {
					return true
				}
			}
			return false
		},
	), nil
}

// EvaluateFromMetrics performs optimized numeric attribute evaluation using pre-extracted attribute data.
// This eliminates the need to iterate through spans to check numeric attributes.
func (naf *numericAttributeFilter) EvaluateFromMetrics(_ context.Context, _ pcommon.TraceID, metrics *TraceMetrics, _ *TraceData) (Decision, error) {
	naf.logger.Debug("Evaluating spans in numeric-tag filter using pre-extracted metrics")

	// Get the effective min/max values
	minVal := int64(math.MinInt64)
	maxVal := int64(math.MaxInt64)
	if naf.minValue != nil {
		minVal = *naf.minValue
	}
	if naf.maxValue != nil {
		maxVal = *naf.maxValue
	}

	// Check resource attributes first
	if values, exists := metrics.NumericResourceAttributes[naf.key]; exists {
		for _, value := range values {
			intValue := int64(value)
			inRange := intValue >= minVal && intValue <= maxVal
			if naf.invertMatch {
				if inRange {
					return NotSampled, nil // Invert: if we find a match, we don't sample
				}
			} else {
				if inRange {
					return Sampled, nil // Normal: if we find a match, we sample
				}
			}
		}
	}

	// Check span attributes
	if values, exists := metrics.NumericSpanAttributes[naf.key]; exists {
		for _, value := range values {
			intValue := int64(value)
			inRange := intValue >= minVal && intValue <= maxVal
			if naf.invertMatch {
				if inRange {
					return NotSampled, nil // Invert: if we find a match, we don't sample
				}
			} else {
				if inRange {
					return Sampled, nil // Normal: if we find a match, we sample
				}
			}
		}
	}

	// For invert match, if we didn't find any matches, we sample
	if naf.invertMatch {
		return Sampled, nil
	}

	return NotSampled, nil
}

// RequiresFullSpanAccess returns false since numeric attribute evaluation can work with pre-extracted metrics.
func (*numericAttributeFilter) RequiresFullSpanAccess() bool {
	return false
}
