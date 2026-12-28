package health

import (
	"fmt"
	"loadbalancer/internal/backend"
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
