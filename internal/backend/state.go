package backend

import "loadbalancer/internal/resilience"

type State uint8

const (
	StateInitializing State = iota
	StateHealthy
	StateUnhealthy
	StateDraining
	StateDisabled
)

func (s State) String() string {
	switch s {
	case StateInitializing:
		return "initializing"
	case StateHealthy:
		return "healthy"
	case StateUnhealthy:
		return "unhealthy"
	case StateDraining:
		return "draining"
	case StateDisabled:
		return "disabled"
	default:
		return "unknown"
	}
}

func (b *Backend) State() State {
	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	return b.state
}

func (b *Backend) SetHealthy(healthy bool) {
	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	b.healthy.Store(healthy)
	if b.state == StateDraining || b.state == StateDisabled {
		return
	}
	if healthy {
		b.state = StateHealthy
	} else {
		b.state = StateUnhealthy
	}
}

// eligibleLocked reports whether lifecycle and active health allow new
// requests. SetHealthy keeps state and the healthy flag in sync, so the state
// alone is authoritative. Callers must hold StateMu.
func (b *Backend) eligibleLocked() bool {
	return b.state == StateHealthy
}

// IsEligible is an advisory snapshot used to build candidate sets: it may be
// stale by the time the request is forwarded, so admit re-checks everything.
func (b *Backend) IsEligible() bool {
	b.StateMu.Lock()
	eligible := b.eligibleLocked()
	b.StateMu.Unlock()
	return eligible &&
		b.breaker.Available() &&
		!b.bulkhead.IsSaturated()
}

// admission holds everything a forwarded request occupies on a backend.
type admission struct {
	circuit  *resilience.Permit
	bulkhead *resilience.BulkheadPermit
}

// admit atomically checks lifecycle and active health, reserves a concurrency
// slot and asks the circuit breaker for a permit. Holding StateMu across the
// whole sequence guarantees BeginDrain never observes a request that is
// admitted after it flipped the state. Lock order: StateMu -> breaker.
func (b *Backend) admit() (admission, bool) {
	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	if !b.eligibleLocked() {
		return admission{}, false
	}
	// Bulkhead first: a refused slot must not consume the breaker's
	// open -> half-open transition or its single trial.
	slot, ok := b.bulkhead.TryAcquire()
	if !ok {
		return admission{}, false
	}
	circuit, ok := b.breaker.Allow()
	if !ok {
		slot.Release()
		return admission{}, false
	}
	b.activeRequests.Add(1)
	return admission{circuit: circuit, bulkhead: slot}, true
}

// release returns every resource taken by admit. Exactly one call per
// successful admit.
func (b *Backend) release(a admission) {
	// No-op when the transport already recorded the outcome; otherwise the
	// request never reached RoundTrip and a half-open trial must be freed.
	a.circuit.Done(resilience.OutcomeNeutral)
	a.bulkhead.Release()

	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	remaining := b.activeRequests.Add(-1)
	if remaining == 0 && b.state == StateDraining {
		b.state = StateDisabled
	}
}

func (b *Backend) BeginDrain() {
	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	if b.state == StateDraining || b.state == StateDisabled {
		return
	}
	if b.activeRequests.Load() == 0 {
		b.state = StateDisabled
		return
	}
	b.state = StateDraining
}

func (b *Backend) Disable() {
	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	b.state = StateDisabled
}

func (b *Backend) IsDraining() bool {
	return b.State() == StateDraining
}

func (b *Backend) IsDisabled() bool {
	return b.State() == StateDisabled
}
