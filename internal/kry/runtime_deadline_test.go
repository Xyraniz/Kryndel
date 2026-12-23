package kry

import (
	"context"
	"testing"
	"time"
)

// Models a deadline whose timer has not yet published cancellation.
type delayedDeadlineContext struct {
	context.Context
	deadline time.Time
}

func (ctx delayedDeadlineContext) Deadline() (time.Time, bool) {
	return ctx.deadline, true
}

func TestExecContextBoundaryChecksElapsedDeadline(t *testing.T) {
	for _, source := range []string{
		"let value: Int = 1\n",
		"fn main() -> Nil { return nil }\n",
	} {
		t.Run(source, func(t *testing.T) {
			program, checker := testProgram(t, source)
			runtime, diagnostic := NewRuntime(program, checker, DefaultLimits(), Sandbox{})
			if diagnostic != nil {
				t.Fatal(diagnostic)
			}
			runtime.Ctx.Ctx = delayedDeadlineContext{context.Background(), time.Now().Add(-time.Second)}
			diagnostic = runtime.run()
			if diagnostic == nil || diagnostic.Category != CatResource || diagnostic.Message != "wall-clock execution limit exceeded" {
				t.Fatalf("expected elapsed deadline diagnostic, got %v", diagnostic)
			}
		})
	}
}

func TestExecContextBoundaryPreservesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	execution := &ExecContext{Ctx: ctx}
	if diagnostic := execution.boundaryFailure(nil, 1, 1); diagnostic == nil || diagnostic.Message != "execution cancelled" {
		t.Fatalf("expected cancellation, got %v", diagnostic)
	}
	execution.Ctx = delayedDeadlineContext{context.Background(), time.Now().Add(time.Hour)}
	if diagnostic := execution.boundaryFailure(nil, 1, 1); diagnostic != nil {
		t.Fatalf("unexpected future deadline failure: %v", diagnostic)
	}
}
