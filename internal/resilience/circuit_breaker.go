package resilience

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type CircuitState uint8

const (
	CircuitClosed CircuitState = iota
	CircuitOpen
	CircuitHalfOpen
)

func (s CircuitState) String() string {
	switch s {
	case CircuitClosed:
		return "closed"
	case CircuitOpen:
		return "open"
	case CircuitHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

type Outcome uint8

const (
	OutcomeNeutral Outcome = iota
	OutcomeSuccess
	OutcomeFailure
)

type CircuitConfig struct {
	FailureThreshold int
	Cooldown         time.Duration
}

func DefaultCircuitConfig() CircuitConfig {
	return CircuitConfig{
		FailureThreshold: 3,
		Cooldown:         10 * time.Second,
	}
}

type CircuitBreaker struct {
	mu            sync.Mutex
	config        CircuitConfig
	state         CircuitState
	failures      int
	openUntil     time.Time
	trialInFlight bool
	generation    uint64
}

type Permit struct {
	breaker    *CircuitBreaker
	generation uint64
	trial      bool
	completed  atomic.Bool
}

func NewCircuitBreaker(config CircuitConfig) (*CircuitBreaker, error) {
	if config.FailureThreshold <= 0 {
		return nil, fmt.Errorf("circuit failure threshold must be positive")
	}
	if config.Cooldown <= 0 {
		return nil, fmt.Errorf("circuit cooldown must be positive")
	}
	return &CircuitBreaker{
		config: config,
		state:  CircuitClosed,
	}, nil
}

func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

func (cb *CircuitBreaker) Available() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	switch cb.state {
	case CircuitClosed:
		return true
	case CircuitOpen:
		return !time.Now().Before(cb.openUntil)
	case CircuitHalfOpen:
		return !cb.trialInFlight
	default:
		return false
	}
}

func (cb *CircuitBreaker) Allow() (*Permit, bool) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	switch cb.state {
	case CircuitClosed:
		return &Permit{
			breaker:    cb,
			generation: cb.generation,
			trial:      false,
		}, true
	case CircuitOpen:
		if time.Now().Before(cb.openUntil) {
			return nil, false
		}
		cb.state = CircuitHalfOpen
		cb.generation++
		cb.trialInFlight = true
		return &Permit{
			breaker:    cb,
			generation: cb.generation,
			trial:      true,
		}, true
	case CircuitHalfOpen:
		if cb.trialInFlight {
			return nil, false
		}
		cb.trialInFlight = true
		return &Permit{
			breaker:    cb,
			generation: cb.generation,
			trial:      true,
		}, true
	default:
		return nil, false
	}
}

func (cb *CircuitBreaker) openLocked() {
	cb.state = CircuitOpen
	cb.generation++
	cb.failures = 0
	cb.trialInFlight = false
	cb.openUntil = time.Now().Add(cb.config.Cooldown)
}

func (cb *CircuitBreaker) closeLocked() {
	cb.state = CircuitClosed
	cb.generation++
	cb.failures = 0
	cb.trialInFlight = false
	cb.openUntil = time.Time{}
}

func (p *Permit) Done(outcome Outcome) {
	if p == nil || p.breaker == nil {
		return
	}
	if !p.completed.CompareAndSwap(false, true) {
		return
	}
	p.breaker.recordOutcome(p, outcome)
}

func (cb *CircuitBreaker) recordOutcome(permit *Permit, outcome Outcome) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if permit.generation != cb.generation {
		return
	}
	switch cb.state {
	case CircuitClosed:
		switch outcome {
		case OutcomeSuccess:
			cb.failures = 0
		case OutcomeFailure:
			cb.failures++
			if cb.failures >= cb.config.FailureThreshold {
				cb.openLocked()
			}
		case OutcomeNeutral:
		}
	case CircuitHalfOpen:
		if !permit.trial {
			return
		}
		cb.trialInFlight = false
		switch outcome {
		case OutcomeSuccess:
			cb.closeLocked()
		case OutcomeFailure:
			cb.openLocked()
		case OutcomeNeutral:
		}
	case CircuitOpen:
	}
}
