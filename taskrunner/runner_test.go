package taskrunner

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestDependenciesAndParallelLimit(t *testing.T) {
	var active, max atomic.Int32
	work := func(context.Context) error {
		n := active.Add(1)
		for {
			old := max.Load()
			if n <= old || max.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		active.Add(-1)
		return nil
	}
	tasks := []Task{{ID: "download", Run: work}, {ID: "audio", DependsOn: []string{"download"}, Run: work}, {ID: "video", DependsOn: []string{"download"}, Run: work}, {ID: "merge", DependsOn: []string{"audio", "video"}, Run: work}}
	got, err := (Runner{Config: Config{MaxParallel: 2}}).Run(context.Background(), tasks)
	if err != nil {
		t.Fatal(err)
	}
	for id, r := range got {
		if r.Status != Success {
			t.Fatalf("%s: %s", id, r.Status)
		}
	}
	if max.Load() > 2 {
		t.Fatalf("parallel limit exceeded: %d", max.Load())
	}
}
func TestRetryThenSuccess(t *testing.T) {
	var calls atomic.Int32
	task := Task{ID: "retry", Run: func(context.Context) error {
		if calls.Add(1) < 3 {
			return errors.New("temporary")
		}
		return nil
	}}
	got, err := (Runner{Config: Config{MaxParallel: 1, MaxRetries: 2}}).Run(context.Background(), []Task{task})
	if err != nil {
		t.Fatal(err)
	}
	if got["retry"].Status != Success || got["retry"].Attempts != 3 {
		t.Fatalf("unexpected result: %+v", got["retry"])
	}
}
func TestFailedDependencyIsSkipped(t *testing.T) {
	tasks := []Task{{ID: "bad", Run: func(context.Context) error { return errors.New("no") }}, {ID: "child", DependsOn: []string{"bad"}, Run: func(context.Context) error { return nil }}}
	got, err := (Runner{Config: Config{MaxParallel: 1}}).Run(context.Background(), tasks)
	if err != nil {
		t.Fatal(err)
	}
	if got["bad"].Status != Failed || got["child"].Status != Skipped {
		t.Fatalf("unexpected results: %+v", got)
	}
}
func TestPanicIsRecovered(t *testing.T) {
	got, err := (Runner{Config: Config{MaxParallel: 1}}).Run(context.Background(), []Task{{ID: "panic", Run: func(context.Context) error { panic("boom") }}})
	if err != nil {
		t.Fatal(err)
	}
	if got["panic"].Status != Failed || got["panic"].Error == "" {
		t.Fatalf("panic not recorded: %+v", got["panic"])
	}
}
func TestCycleAndInvalidDependency(t *testing.T) {
	r := Runner{Config: Config{MaxParallel: 1}}
	_, err := r.Run(context.Background(), []Task{{ID: "a", DependsOn: []string{"b"}, Run: func(context.Context) error { return nil }}, {ID: "b", DependsOn: []string{"a"}, Run: func(context.Context) error { return nil }}})
	if err == nil {
		t.Fatal("expected cycle error")
	}
	_, err = r.Run(context.Background(), []Task{{ID: "a", DependsOn: []string{"missing"}, Run: func(context.Context) error { return nil }}})
	if err == nil {
		t.Fatal("expected missing dependency error")
	}
}
func TestDuplicateID(t *testing.T) {
	fn := func(context.Context) error { return nil }
	_, err := (Runner{Config: Config{MaxParallel: 1}}).Run(context.Background(), []Task{{ID: "x", Run: fn}, {ID: "x", Run: fn}})
	if err == nil {
		t.Fatal("expected duplicate ID error")
	}
}
func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	task := Task{ID: "slow", Run: func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }}
	go func() { <-started; cancel() }()
	got, err := (Runner{Config: Config{MaxParallel: 1}}).Run(ctx, []Task{task, {ID: "later", Run: func(context.Context) error { return nil }}})
	if err != nil {
		t.Fatal(err)
	}
	if got["slow"].Status != Cancelled || got["later"].Status != Cancelled {
		t.Fatalf("unexpected cancellation: %+v", got)
	}
}
