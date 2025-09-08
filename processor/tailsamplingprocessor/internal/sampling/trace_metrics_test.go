// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sampling

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"
)

func TestExtractTraceMetrics(t *testing.T) {
	// Create a test trace with various spans
	traces := ptrace.NewTraces()
	rs := traces.ResourceSpans().AppendEmpty()
	resource := rs.Resource()
	resource.Attributes().PutStr("service.name", "test-service")
	resource.Attributes().PutInt("resource.int", 123)
	resource.Attributes().PutBool("resource.bool", true)

	ss := rs.ScopeSpans().AppendEmpty()

	// Add span 1 - OK status
	span1 := ss.Spans().AppendEmpty()
	span1.SetName("operation1")
	span1.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Unix(1000, 0)))
	span1.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Unix(1001, 0)))
	span1.Status().SetCode(ptrace.StatusCodeOk)
	span1.Attributes().PutStr("span.attr", "value1")
	span1.Attributes().PutInt("span.int", 456)
	span1.Attributes().PutBool("span.bool", false)

	// Add span 2 - Error status
	span2 := ss.Spans().AppendEmpty()
	span2.SetName("operation2")
	span2.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Unix(999, 0))) // Earlier start
	span2.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Unix(1002, 0)))  // Later end
	span2.Status().SetCode(ptrace.StatusCodeError)
	span2.Attributes().PutStr("span.attr", "value2")
	span2.Attributes().PutInt("span.int", 789)
	span2.Attributes().PutBool("span.bool", true)

	// Create TraceData
	spanCount := &atomic.Int64{}
	spanCount.Store(2)
	traceData := &TraceData{
		ArrivalTime:     time.Now(),
		SpanCount:       spanCount,
		ReceivedBatches: traces,
	}

	// Extract metrics
	metrics := ExtractTraceMetrics(traceData)

	// Verify timing data
	assert.Equal(t, pcommon.NewTimestampFromTime(time.Unix(999, 0)), metrics.MinTimestamp)
	assert.Equal(t, pcommon.NewTimestampFromTime(time.Unix(1002, 0)), metrics.MaxTimestamp)
	assert.Equal(t, time.Duration(3)*time.Second, metrics.TotalDuration)

	// Verify span count
	assert.Equal(t, int64(2), metrics.SpanCount)
	assert.Equal(t, int64(1), metrics.ErrorSpanCount)

	// Verify status codes
	assert.Equal(t, 1, metrics.StatusCodes[ptrace.StatusCodeOk])
	assert.Equal(t, 1, metrics.StatusCodes[ptrace.StatusCodeError])
	assert.True(t, metrics.HasOkStatus)
	assert.True(t, metrics.HasErrorStatus)

	// Verify resource attributes
	assert.Contains(t, metrics.ResourceAttributes["service.name"], "test-service")
	assert.Contains(t, metrics.NumericResourceAttributes["resource.int"], float64(123))
	assert.Contains(t, metrics.BooleanResourceAttributes["resource.bool"], true)

	// Verify span attributes
	assert.Contains(t, metrics.SpanAttributes["span.attr"], "value1")
	assert.Contains(t, metrics.SpanAttributes["span.attr"], "value2")
	assert.Contains(t, metrics.NumericSpanAttributes["span.int"], float64(456))
	assert.Contains(t, metrics.NumericSpanAttributes["span.int"], float64(789))
	assert.Contains(t, metrics.BooleanSpanAttributes["span.bool"], false)
	assert.Contains(t, metrics.BooleanSpanAttributes["span.bool"], true)

	// Verify operation names
	assert.Contains(t, metrics.OperationNames, "operation1")
	assert.Contains(t, metrics.OperationNames, "operation2")

	// Verify service names
	assert.Contains(t, metrics.ServiceNames, "test-service")
}

//nolint:usetesting // We need a context that's not tied to the test lifecycle for policy evaluation
func TestOptimizedPolicyEvaluation(t *testing.T) {
	// Create a test trace
	traces := ptrace.NewTraces()
	rs := traces.ResourceSpans().AppendEmpty()
	ss := rs.ScopeSpans().AppendEmpty()

	span := ss.Spans().AppendEmpty()
	span.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Unix(1000, 0)))
	span.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Unix(1005, 0))) // 5 second duration
	span.Status().SetCode(ptrace.StatusCodeError)

	spanCount := &atomic.Int64{}
	spanCount.Store(1)
	traceData := &TraceData{
		ArrivalTime:     time.Now(),
		SpanCount:       spanCount,
		ReceivedBatches: traces,
	}

	// Extract metrics
	metrics := ExtractTraceMetrics(traceData)

	// Test latency policy optimization
	settings := component.TelemetrySettings{Logger: zap.NewNop()}
	latencyPolicyEvaluator := NewLatency(settings, 3000, 0)
	latencyPolicy := latencyPolicyEvaluator.(OptimizedPolicyEvaluator)

	// Test both evaluation methods should give same result
	traceID := pcommon.NewTraceIDEmpty()

	standardDecision, err := latencyPolicy.Evaluate(context.Background(), traceID, traceData)
	require.NoError(t, err)

	optimizedDecision, err := latencyPolicy.EvaluateFromMetrics(context.Background(), traceID, metrics, traceData)
	require.NoError(t, err)

	assert.Equal(t, standardDecision, optimizedDecision)
	assert.Equal(t, Sampled, optimizedDecision) // 5 second duration > 3 second threshold

	// Test status code policy optimization
	statusPolicyEvaluator, err := NewStatusCodeFilter(settings, []string{"ERROR"})
	require.NoError(t, err)
	statusPolicy := statusPolicyEvaluator.(OptimizedPolicyEvaluator)

	standardDecision, err = statusPolicy.Evaluate(context.Background(), traceID, traceData)
	require.NoError(t, err)

	optimizedDecision, err = statusPolicy.EvaluateFromMetrics(context.Background(), traceID, metrics, traceData)
	require.NoError(t, err)

	assert.Equal(t, standardDecision, optimizedDecision)
	assert.Equal(t, Sampled, optimizedDecision) // Has error status

	// Test span count policy optimization
	spanCountPolicyEvaluator := NewSpanCount(settings, 1, 5)
	spanCountPolicy := spanCountPolicyEvaluator.(OptimizedPolicyEvaluator)

	standardDecision, err = spanCountPolicy.Evaluate(context.Background(), traceID, traceData)
	require.NoError(t, err)

	optimizedDecision, err = spanCountPolicy.EvaluateFromMetrics(context.Background(), traceID, metrics, traceData)
	require.NoError(t, err)

	assert.Equal(t, standardDecision, optimizedDecision)
	assert.Equal(t, Sampled, optimizedDecision) // 1 span is within 1-5 range
}

func TestRequiresFullSpanAccess(t *testing.T) {
	// Test that optimizable policies return false
	latencyPolicy := &latency{}
	assert.False(t, latencyPolicy.RequiresFullSpanAccess())

	statusPolicy := &statusCodeFilter{}
	assert.False(t, statusPolicy.RequiresFullSpanAccess())

	spanCountPolicy := &spanCount{}
	assert.False(t, spanCountPolicy.RequiresFullSpanAccess())

	probPolicy := &probabilisticSampler{}
	assert.False(t, probPolicy.RequiresFullSpanAccess())

	alwaysPolicy := &alwaysSample{}
	assert.False(t, alwaysPolicy.RequiresFullSpanAccess())

	// Test that complex policies return true
	ottlPolicy := &ottlConditionFilter{}
	assert.True(t, ottlPolicy.RequiresFullSpanAccess())

	compositePolicy := &Composite{}
	assert.True(t, compositePolicy.RequiresFullSpanAccess())

	andPolicy := &And{}
	assert.True(t, andPolicy.RequiresFullSpanAccess())
}
