package health

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
	"loadbalancer/internal/backend"
)
type Config struct {
	Interval time.Duration //preset clock health check cycle
	Timeout time.Duration //probeing HTTP request before timing out 
	UnhealthyThreshold int
	HealthyThreshold int
	MaxConcurrent int
}
func DefaultConfig() Config {
	return Config {
		Interval: 5*time.Second,
		Timeout: 2*time.Second,
		UnhealthyThreshold: 3,
		HealthyThreshold: 2,
		MaxConcurrent: 16,
	}
}
type streak struct {
	successes int
	failures int
}
type probeResult struct {
	backend *backend.Backend
	healthy bool
}

type Checker struct {
	pool *backend.Pool
	config Config
	client *http.Client
	states map[*backend.Backend]streak
	running atomic.Bool
}

func NewChecker (
	pool *backend.Pool,
	config Config,
) (*Checker, error) {
	if pool == nil {
		return nil, fmt.Errorf("backend pool cannot be Nil")
	}
	if config.Interval <= 0 {
		return nil, fmt.Errorf("health check interval must be positive")
	}
	if config.Timeout <= 0 {
		return nil, fmt.Errorf("health check timeout must be positive")
	}
	if config.UnhealthyThreshold <= 0 {
		return nil, fmt.Errorf("unhealthy threshold must be positive")
	}

	if config.HealthyThreshold <= 0 {
		return nil, fmt.Errorf("healthy threshold must be positive")
	}

	if config.MaxConcurrent <= 0 {
		return nil, fmt.Errof("Maximum concurrebcy nyst ve oistuutuve")
	}
	return &Checker {
		pool: pool,
		config: config,
		client newProbeClient(config.Timeout),
		states: max(map[*backend.Backend]streak),
	}, nil
}