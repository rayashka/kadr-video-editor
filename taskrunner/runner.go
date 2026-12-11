// Package taskrunner executes a dependency graph of tasks with bounded parallelism.
package taskrunner

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"
)

type Status string

const (
	Success   Status = "success"
	Failed    Status = "failed"
	Skipped   Status = "skipped"
	Cancelled Status = "cancelled"
)

type Task struct {
	ID        string
	DependsOn []string
	Run       func(context.Context) error
}
type Result struct {
	ID       string `json:"id"`
	Status   Status `json:"status"`
	Attempts int    `json:"attempts"`
	Error    string `json:"error,omitempty"`
}
type Config struct {
	MaxParallel int
	MaxRetries  int
	RetryDelay  time.Duration
}
type Runner struct{ Config Config }

var ErrInvalidConfig = errors.New("max parallel must be greater than zero and retries cannot be negative")

func (r Runner) Run(ctx context.Context, tasks []Task) (map[string]Result, error) {
	if r.Config.MaxParallel <= 0 || r.Config.MaxRetries < 0 {
		return nil, ErrInvalidConfig
	}
	byID := make(map[string]Task, len(tasks))
	for _, t := range tasks {
		if t.ID == "" {
			return nil, errors.New("task ID cannot be empty")
		}
		if _, ok := byID[t.ID]; ok {
			return nil, fmt.Errorf("duplicate task ID %q", t.ID)
		}
		if t.Run == nil {
			return nil, fmt.Errorf("task %q has no Run function", t.ID)
		}
		byID[t.ID] = t
	}
	for _, t := range tasks {
		for _, d := range t.DependsOn {
			if _, ok := byID[d]; !ok {
				return nil, fmt.Errorf("task %q depends on unknown task %q", t.ID, d)
			}
			if d == t.ID {
				return nil, fmt.Errorf("task %q depends on itself", t.ID)
			}
		}
	}
	if err := checkCycles(byID); err != nil {
		return nil, err
	}
	results := make(map[string]Result, len(tasks))
	for _, t := range tasks {
		results[t.ID] = Result{ID: t.ID}
	}
	if len(tasks) == 0 {
		return results, nil
	}
	type completion struct {
		id        string
		attempts  int
		err       error
		cancelled bool
	}
	done := make(chan completion, len(tasks))
	running := 0
	finished := 0
	started := make(map[string]bool, len(tasks))
	launch := func(t Task) {
		started[t.ID] = true
		running++
		go func() {
			attempts := 0
			var err error
			for attempts = 1; attempts <= r.Config.MaxRetries+1; attempts++ {
				if ctx.Err() != nil {
					done <- completion{id: t.ID, attempts: attempts - 1, err: ctx.Err(), cancelled: true}
					return
				}
				err = callTask(ctx, t.Run)
				if err == nil {
					done <- completion{id: t.ID, attempts: attempts}
					return
				}
				if ctx.Err() != nil {
					done <- completion{id: t.ID, attempts: attempts, err: ctx.Err(), cancelled: true}
					return
				}
				if attempts <= r.Config.MaxRetries {
					timer := time.NewTimer(r.Config.RetryDelay)
					select {
					case <-ctx.Done():
						if !timer.Stop() {
							<-timer.C
						}
						done <- completion{id: t.ID, attempts: attempts, err: ctx.Err(), cancelled: true}
						return
					case <-timer.C:
					}
				}
			}
			done <- completion{id: t.ID, attempts: r.Config.MaxRetries + 1, err: err}
		}()
	}
	for finished < len(tasks) {
		if ctx.Err() != nil {
			for _, t := range tasks {
				if results[t.ID].Status == "" {
					ready := true
					for _, d := range t.DependsOn {
						if results[d].Status == "" {
							ready = false
						}
					}
					if ready && running == 0 {
						results[t.ID] = Result{ID: t.ID, Status: Cancelled}
						finished++
					}
				}
			}
		}
		launched := false
		if ctx.Err() == nil {
			for _, t := range tasks {
				if running >= r.Config.MaxParallel {
					break
				}
				if results[t.ID].Status != "" || started[t.ID] {
					continue
				}
				ready := true
				blocked := false
				for _, d := range t.DependsOn {
					dep := results[d]
					if dep.Status == "" {
						ready = false
					}
					if dep.Status == Failed || dep.Status == Skipped || dep.Status == Cancelled {
						blocked = true
					}
				}
				if blocked {
					results[t.ID] = Result{ID: t.ID, Status: Skipped}
					finished++
					continue
				}
				if ready {
					launch(t)
					launched = true
				}
			}
		}
		if running == 0 {
			if finished >= len(tasks) {
				break
			}
			if !launched { // Any remaining task can only be waiting for a dependency already classified.
				for _, t := range tasks {
					if results[t.ID].Status == "" {
						results[t.ID] = Result{ID: t.ID, Status: Skipped}
						finished++
					}
				}
			}
			continue
		}
		c := <-done
		running--
		finished++
		res := Result{ID: c.id, Attempts: c.attempts}
		if c.cancelled {
			res.Status = Cancelled
		} else if c.err != nil {
			res.Status = Failed
			res.Error = c.err.Error()
		} else {
			res.Status = Success
		}
		results[c.id] = res
	}
	return results, nil
}

func callTask(ctx context.Context, fn func(context.Context) error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("task panic: %v", p)
		}
	}()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fn(ctx)
}
func checkCycles(tasks map[string]Task) error {
	state := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if state[id] == 1 {
			return fmt.Errorf("dependency cycle detected at task %q", id)
		}
		if state[id] == 2 {
			return nil
		}
		state[id] = 1
		for _, d := range tasks[id].DependsOn {
			if err := visit(d); err != nil {
				return err
			}
		}
		state[id] = 2
		return nil
	}
	ids := make([]string, 0, len(tasks))
	for id := range tasks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}
