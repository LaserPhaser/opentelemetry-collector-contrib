// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sampling // import "github.com/open-telemetry/opentelemetry-collector-contrib/processor/tailsamplingprocessor/internal/sampling"

import (
	"time"

	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	tracesdk "go.opentelemetry.io/otel/trace"
)

// TraceMetrics contains pre-extracted data from trace spans to optimize policy evaluation.
// This allows most policies to make decisions without iterating through spans.
type TraceMetrics struct {
	// Timing data (for latency policies)
	MinTimestamp  pcommon.Timestamp
	MaxTimestamp  pcommon.Timestamp
	TotalDuration time.Duration

	// Count data (for span count policies)
	SpanCount      int64
	ErrorSpanCount int64

	// Status codes (for status code policies)
	StatusCodes    map[ptrace.StatusCode]int // status -> count
	HasErrorStatus bool
	HasOkStatus    bool

	// Attributes (for attribute filter policies)
	ResourceAttributes map[string][]string // key -> all unique values found
	SpanAttributes     map[string][]string // key -> all unique values found

	// Trace state (for trace state policies)
	TraceStates map[string]string // key -> value

	// Service/operation names (common filter targets)
	ServiceNames   []string
	OperationNames []string

	// Numeric attributes for numeric filters
	NumericResourceAttributes map[string][]float64 // key -> all numeric values
	NumericSpanAttributes     map[string][]float64 // key -> all numeric values

	// Boolean attributes for boolean filters
	BooleanResourceAttributes map[string][]bool // key -> all boolean values
	BooleanSpanAttributes     map[string][]bool // key -> all boolean values
}

// ExtractTraceMetrics performs a single traversal of trace data to extract all commonly needed information.
// This eliminates the need for each policy to iterate through spans independently.
func ExtractTraceMetrics(trace *TraceData) *TraceMetrics {
	metrics := &TraceMetrics{
		StatusCodes:               make(map[ptrace.StatusCode]int),
		ResourceAttributes:        make(map[string][]string),
		SpanAttributes:            make(map[string][]string),
		TraceStates:               make(map[string]string),
		ServiceNames:              make([]string, 0),
		OperationNames:            make([]string, 0),
		NumericResourceAttributes: make(map[string][]float64),
		NumericSpanAttributes:     make(map[string][]float64),
		BooleanResourceAttributes: make(map[string][]bool),
		BooleanSpanAttributes:     make(map[string][]bool),
	}

	trace.Lock()
	defer trace.Unlock()
	batches := trace.ReceivedBatches

	// Single iteration through all spans to extract all needed data
	for i := 0; i < batches.ResourceSpans().Len(); i++ {
		rs := batches.ResourceSpans().At(i)
		resource := rs.Resource()

		// Extract resource attributes once per resource
		extractAllAttributes(resource.Attributes(), metrics.ResourceAttributes,
			metrics.NumericResourceAttributes, metrics.BooleanResourceAttributes)

		// Extract service name from resource attributes
		if serviceName, exists := resource.Attributes().Get("service.name"); exists {
			metrics.ServiceNames = appendUnique(metrics.ServiceNames, serviceName.Str())
		}

		for j := 0; j < rs.ScopeSpans().Len(); j++ {
			ss := rs.ScopeSpans().At(j)
			for k := 0; k < ss.Spans().Len(); k++ {
				span := ss.Spans().At(k)

				// Extract timing data
				if metrics.MinTimestamp == 0 || span.StartTimestamp() < metrics.MinTimestamp {
					metrics.MinTimestamp = span.StartTimestamp()
				}
				if span.EndTimestamp() > metrics.MaxTimestamp {
					metrics.MaxTimestamp = span.EndTimestamp()
				}

				// Extract status codes
				statusCode := span.Status().Code()
				metrics.StatusCodes[statusCode]++
				if statusCode == ptrace.StatusCodeError {
					metrics.HasErrorStatus = true
					metrics.ErrorSpanCount++
				}
				if statusCode == ptrace.StatusCodeOk {
					metrics.HasOkStatus = true
				}

				// Extract span attributes
				extractAllAttributes(span.Attributes(), metrics.SpanAttributes,
					metrics.NumericSpanAttributes, metrics.BooleanSpanAttributes)

				// Extract trace state
				extractTraceState(span.TraceState(), metrics.TraceStates)

				// Extract operation names
				if name := span.Name(); name != "" {
					metrics.OperationNames = appendUnique(metrics.OperationNames, name)
				}

				metrics.SpanCount++
			}
		}
	}

	// Calculate derived metrics
	if metrics.MaxTimestamp > metrics.MinTimestamp {
		metrics.TotalDuration = metrics.MaxTimestamp.AsTime().Sub(metrics.MinTimestamp.AsTime())
	}

	return metrics
}

// extractAllAttributes extracts string, numeric, and boolean attributes from an attribute map
func extractAllAttributes(attrs pcommon.Map, stringAttrs map[string][]string,
	numericAttrs map[string][]float64, booleanAttrs map[string][]bool,
) {
	attrs.Range(func(key string, value pcommon.Value) bool {
		switch value.Type() {
		case pcommon.ValueTypeStr:
			stringAttrs[key] = appendUnique(stringAttrs[key], value.Str())
		case pcommon.ValueTypeInt:
			numericAttrs[key] = appendUniqueFloat64(numericAttrs[key], float64(value.Int()))
		case pcommon.ValueTypeDouble:
			numericAttrs[key] = appendUniqueFloat64(numericAttrs[key], value.Double())
		case pcommon.ValueTypeBool:
			booleanAttrs[key] = appendUniqueBool(booleanAttrs[key], value.Bool())
		}
		return true
	})
}

// extractTraceState extracts trace state key-value pairs
func extractTraceState(traceState pcommon.TraceState, traceStates map[string]string) {
	if traceState.AsRaw() == "" {
		return
	}

	_, err := tracesdk.ParseTraceState(traceState.AsRaw())
	if err != nil {
		return
	}

	// Extract all trace state entries
	// Note: OpenTelemetry Go SDK doesn't provide a way to iterate over all entries,
	// so we would need to implement parsing ourselves or use reflection.
	// For now, we'll just store the raw trace state and let policies parse it as needed.
	traceStates["_raw"] = traceState.AsRaw()
}

// Helper functions to maintain unique slices
func appendUnique(slice []string, item string) []string {
	for _, existing := range slice {
		if existing == item {
			return slice
		}
	}
	return append(slice, item)
}

func appendUniqueFloat64(slice []float64, item float64) []float64 {
	for _, existing := range slice {
		if existing == item {
			return slice
		}
	}
	return append(slice, item)
}

func appendUniqueBool(slice []bool, item bool) []bool {
	for _, existing := range slice {
		if existing == item {
			return slice
		}
	}
	return append(slice, item)
}
