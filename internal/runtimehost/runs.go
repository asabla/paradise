// Package runtimehost implements the process-local reference invocation runtime.
package runtimehost

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/runproof"
	"github.com/google/uuid"
)

var (
	errMissing    = errors.New("run_or_session_not_found")
	errBusy       = errors.New("session_busy")
	errFull       = errors.New("run_capacity_reached")
	errTransition = errors.New("invalid_transition")
	errExpired    = errors.New("cursor_expired")
	errCursor     = errors.New("invalid_cursor")
)

type Invocation struct {
	Profile string          `json:"profile"`
	Session string          `json:"session,omitempty"`
	Input   json.RawMessage `json:"input"`
}
type Status struct {
	ID       string          `json:"id"`
	Profile  string          `json:"profile"`
	Session  string          `json:"session,omitempty"`
	State    string          `json:"state"`
	Approval string          `json:"approval,omitempty"`
	Result   json.RawMessage `json:"result,omitempty"`
}
type Event struct {
	Sequence uint64          `json:"sequence"`
	Type     string          `json:"type"`
	Data     json.RawMessage `json:"data,omitempty"`
}
type scope struct {
	project   string
	principal identity.Principal
}
type record struct {
	startedAt, endedAt time.Time
	originKey          string
	finalizing         bool
	Status
	lastCompleted json.RawMessage
	owner         scope
	events        []Event
	sequence      uint64
	changed       chan struct{}
	cancel        context.CancelFunc
	decision      chan bool
}

func (r *record) terminal() bool {
	return r.State == "completed" || r.State == "cancelled" || r.State == "failed"
}

type projectRuns struct {
	runs     map[string]*record
	order    []string
	sessions map[string]string // session ID to its latest run
}
type Engine struct {
	disableApprovals bool
	mu               sync.Mutex
	projects         map[string]*projectRuns
	capacity         int
	history          int
	execute          Executor
	sessions         *sessionDatabase
}

// Executor receives only application input, the previous completed session
// result and a per-run control interface. The access token stays in the host.
type Executor func(context.Context, json.RawMessage, json.RawMessage, *Control) (json.RawMessage, error)
type Control struct {
	engine *Engine
	run    *record
}

func New(capacity, history int, execute Executor) (*Engine, error) {
	if capacity < 1 || history < 1 || execute == nil {
		return nil, errors.New("positive run and history capacities and an executor are required")
	}
	return &Engine{projects: map[string]*projectRuns{}, capacity: capacity, history: history, execute: execute}, nil
}
func (e *Engine) event(r *record, kind string, v json.RawMessage) {
	switch kind {
	case "started":
		r.startedAt = time.Now()
	case "completed", "failed", "cancelled":
		// Using the monotonic duration avoids an inverted interval after a wall-clock correction.
		r.endedAt = r.startedAt.Add(time.Since(r.startedAt))
	}
	r.sequence++
	if len(r.events) == e.history {
		copy(r.events, r.events[1:])
		r.events = r.events[:len(r.events)-1]
	}
	r.events = append(r.events, Event{r.sequence, kind, append(json.RawMessage(nil), v...)})
	close(r.changed)
	r.changed = make(chan struct{})
}
func (e *Engine) submit(ctx context.Context, owner scope, in Invocation) (Status, error) {
	var lease *sessionLease
	var previous json.RawMessage
	fresh := in.Session == ""
	if in.Profile == "session" {
		if fresh {
			in.Session = uuid.NewString()
		}
		if e.sessions != nil {
			var err error
			lease, previous, err = e.sessions.begin(ctx, owner, in.Session, fresh)
			if err != nil {
				return Status{}, err
			}
		}
	}
	started := false
	defer func() {
		if lease != nil && !started {
			lease.close()
		}
	}()
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.projects[owner.project]
	if p == nil {
		p = &projectRuns{runs: map[string]*record{}, sessions: map[string]string{}}
		e.projects[owner.project] = p
	}
	if in.Session != "" && !fresh && lease == nil {
		prior := p.runs[p.sessions[in.Session]]
		if prior == nil || prior.owner != owner {
			return Status{}, errMissing
		}
		if !prior.terminal() {
			return Status{}, errBusy
		}
		previous = prior.lastCompleted
	}
	if len(p.runs) >= e.capacity {
		victim := -1
		for i, id := range p.order {
			if p.runs[id].terminal() {
				victim = i
				break
			}
		}
		if victim == -1 {
			return Status{}, errFull
		}
		id := p.order[victim]
		old := p.runs[id]
		if old.Session != "" && p.sessions[old.Session] == id {
			delete(p.sessions, old.Session)
		}
		delete(p.runs, id)
		p.order = append(p.order[:victim], p.order[victim+1:]...)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &record{originKey: runproof.Random(), Status: Status{ID: uuid.NewString(), Profile: in.Profile, Session: in.Session, State: "running"}, lastCompleted: previous, owner: owner, changed: make(chan struct{}), cancel: cancel}
	p.runs[r.ID] = r
	p.order = append(p.order, r.ID)
	if in.Session != "" {
		p.sessions[in.Session] = r.ID
	}
	e.event(r, "started", nil)
	started = true
	go e.executeRun(ctx, r, in.Input, previous, lease)
	return r.Status, nil
}
func (e *Engine) executeRun(ctx context.Context, r *record, input, previous json.RawMessage, lease *sessionLease) {
	if lease != nil {
		defer lease.close()
	}
	defer r.cancel()
	output, err := e.execute(ctx, input, previous, &Control{e, r})
	e.mu.Lock()
	defer e.mu.Unlock()
	if r.terminal() {
		return
	}
	if err == nil && lease != nil && json.Valid(output) {
		r.finalizing = true
		e.mu.Unlock()
		err = lease.save(ctx, r.ID, output)
		e.mu.Lock()
		r.finalizing = false
	}
	if err != nil || !json.Valid(output) {
		r.State = "failed"
		e.event(r, "failed", nil)
		return
	}
	r.State = "completed"
	r.Result = append(json.RawMessage(nil), output...)
	if r.Session != "" {
		r.lastCompleted = r.Result
	}
	e.event(r, "completed", r.Result)
}
func (c *Control) Emit(data json.RawMessage) error {
	c.engine.mu.Lock()
	defer c.engine.mu.Unlock()
	if c.run.State != "running" || !json.Valid(data) {
		return errTransition
	}
	c.engine.event(c.run, "output", data)
	return nil
}
func (c *Control) AwaitApproval(ctx context.Context) (bool, error) {
	e, r := c.engine, c.run
	if e.disableApprovals {
		return false, errors.New("approval capability unavailable")
	}
	e.mu.Lock()
	if r.State != "running" {
		e.mu.Unlock()
		return false, errTransition
	}
	r.Approval = uuid.NewString()
	r.State = "paused"
	r.decision = make(chan bool, 1)
	wait := r.decision
	data, _ := json.Marshal(r.Approval)
	e.event(r, "approval_requested", data)
	e.mu.Unlock()
	select {
	case decision := <-wait:
		return decision, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}
func (e *Engine) lookup(caller scope, id string, requireOwner bool) (*record, error) {
	p := e.projects[caller.project]
	if p == nil {
		return nil, errMissing
	}
	r := p.runs[id]
	if r == nil || requireOwner && r.owner != caller {
		return nil, errMissing
	}
	return r, nil
}
func (e *Engine) status(caller scope, id string) (Status, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, err := e.lookup(caller, id, true)
	if err != nil {
		return Status{}, err
	}
	return r.Status, nil
}
func (e *Engine) decide(caller scope, id, approval string, allowed bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, err := e.lookup(caller, id, false)
	if err != nil {
		return err
	}
	if r.State != "paused" || r.Approval != approval {
		return errTransition
	}
	r.State = "running"
	r.Approval = ""
	data, _ := json.Marshal(allowed)
	e.event(r, "approval_resolved", data)
	r.decision <- allowed
	r.decision = nil
	return nil
}
func (e *Engine) cancelRun(caller scope, id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, err := e.lookup(caller, id, false)
	if err != nil {
		return err
	}
	if r.State == "cancelled" {
		return nil
	}
	if r.terminal() || r.finalizing {
		return errTransition
	}
	r.State = "cancelled"
	r.Approval = ""
	r.cancel()
	e.event(r, "cancelled", nil)
	return nil
}
func (e *Engine) replay(caller scope, id string, after uint64) ([]Event, <-chan struct{}, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, err := e.lookup(caller, id, true)
	if err != nil {
		return nil, nil, false, err
	}
	first := r.events[0].Sequence
	if after < first-1 {
		return nil, nil, false, errExpired
	}
	if after > r.sequence {
		return nil, nil, false, errCursor
	}
	events := append([]Event(nil), r.events[after-(first-1):]...)
	return events, r.changed, r.terminal(), nil
}
