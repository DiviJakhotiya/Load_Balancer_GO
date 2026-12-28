package health

import (
	"fmt"
	"loadbalancer/internal/backend"
	"log"
	"net/http"
	"sync"
	"time"
)

type PassiveConfig struct {
	FailureThreshold int
	Cooldown         time.Duration
}

func DefaultPassiveConfig() PassiveConfig {
	return PassiveConfig{
		FailureThreshold: 3,
		Cooldown:         10 * time.Second,
	}
}

type PassiveMonitor struct {
	backend  *backend.Backend
	config   PassiveConfig
	mu       sync.Mutex
	failures int
}

func NewPassiveMonitor(
	b *backend.Backend,
	config PassiveConfig,
) (*PassiveMonitor, error) {
	if b == nil {
		return nil, fmt.Errorf("backend cannot be nil")
	}
	if config.FailureThreshold <= 0 {
		return nil, fmt.Errorf("passive failure threshold must be positive")
	}
	if config.Cooldown <= 0 {
		return nil, fmt.Errorf("passive cooldown must be positive")
	}
	return &PassiveMonitor{
		backend: b,
		config:  config,
	}, nil
}
func isFailure(statusCode int, err error) bool {
	if err != nil {
		return true
	}
	switch statusCode {
	case http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func isSuccess(statusCode int, err error) bool {
	if err != nil {
		return false
	}
	return statusCode >= 200 && statusCode < 400
}

func (m *PassiveMonitor) Observe(
	statusCode int,
	err error,
) {
	failed := isFailure(statusCode, err)
	succeeded := isSuccess(statusCode, err)

	if !failed && !succeeded {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.backend.IsPassivelyEjected() {
		return
	}
	if succeeded {
		m.failures = 0
		return
	}
	m.failures++
	if m.failures < m.config.FailureThreshold {
		return
	}
	m.backend.EjectFor(m.config.Cooldown)
	log.Printf("[Passive Health] Backend %s ejected %s after %d failures", m.backend.Address(), m.config.Cooldown, m.failures)
	m.failures = 0
}
