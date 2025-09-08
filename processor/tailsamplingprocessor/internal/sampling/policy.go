// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sampling // import "github.com/open-telemetry/opentelemetry-collector-contrib/processor/tailsamplingprocessor/internal/sampling"

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
)

// TraceData stores the sampling related trace data.
type TraceData struct {
	sync.Mutex
	// Arrival time the first span for the trace was received.
	ArrivalTime time.Time
	// DecisionTime time when sampling decision was taken.
	DecisionTime time.Time
	// SpanCount track the number of spans on the trace.
	SpanCount *atomic.Int64
	// ReceivedBatches stores all the batches received for the trace.
	ReceivedBatches ptrace.Traces
	// FinalDecision.
	FinalDecision Decision
}

// Decision gives the status of sampling decision.
type Decision int32

const (
	// Unspecified indicates that the status of the decision was not set yet.
	Unspecified Decision = iota
	// Pending indicates that the policy was not evaluated yet.
	Pending
	// Sampled is used to indicate that the decision was already taken
	// to sample the data.
	Sampled
	// NotSampled is used to indicate that the decision was already taken
	// to not sample the data.
	NotSampled
	// Dropped is used to indicate that a trace should be dropped regardless of
	// all other decisions.
	Dropped
	// Skipped is used to indicate that trace should be skipped in making
	// decisions process.
	Skipped
	// Continued is used to indicate that trace does not match any skipped condition
	// decisions process.
	Continued
	// Error is used to indicate that policy evaluation was not succeeded.
	Error
	// InvertSampled is used on the invert match flow and indicates to sample
	// the data.
	InvertSampled
	// InvertNotSampled is used on the invert match flow and indicates to not
	// sample the data.
	InvertNotSampled
)

// PolicyEvaluator implements a tail-based sampling policy evaluator,
// which makes a sampling decision for a given trace when requested.
type PolicyEvaluator interface {
	// Evaluate looks at the trace data and returns a corresponding SamplingDecision.
	Evaluate(ctx context.Context, traceID pcommon.TraceID, trace *TraceData) (Decision, error)
}

// OptimizedPolicyEvaluator extends PolicyEvaluator with optimized evaluation methods
// that can work with pre-extracted trace metrics to avoid repeated span iteration.
type OptimizedPolicyEvaluator interface {
	PolicyEvaluator

	// EvaluateFromMetrics performs policy evaluation using pre-extracted trace metrics.
	// This eliminates the need to iterate through spans for most policies.
	// If the policy cannot make a decision from metrics alone, it should fall back to Evaluate().
	EvaluateFromMetrics(ctx context.Context, traceID pcommon.TraceID, metrics *TraceMetrics, trace *TraceData) (Decision, error)

	// RequiresFullSpanAccess returns true if this policy needs access to raw span data
	// and cannot be optimized using pre-extracted metrics.
	RequiresFullSpanAccess() bool
}
