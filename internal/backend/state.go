package backend

import "time"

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

func (b *Backend) eligibleLocked() bool {
	return b.state == StateHealthy &&
		b.healthy.Load() &&
		!b.IsPassivelyEjected()
}

func (b *Backend) IsEligible() bool {
	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	return b.eligibleLocked()
}

func (b *Backend) EjectFor(duration time.Duration) {
	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	deadline := time.Now().Add(duration)
	b.passiveUntil.Store(&deadline)
}

func (b *Backend) tryAcquire() bool {
	b.StateMu.Lock()
	defer b.StateMu.Unlock()
	if !b.eligibleLocked() {
		return false
	}
	b.activeRequests.Add(1)
	return true
}

func (b *Backend) release() {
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
