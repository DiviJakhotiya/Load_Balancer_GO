package health

import (
	"context"
	"fmt"
	"loadbalancer/internal/backend"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Interval           time.Duration //preset clock health check cycle
	Timeout            time.Duration //probeing HTTP request before timing out
	UnhealthyThreshold int
	HealthyThreshold   int
	MaxConcurrent      int
}

func DefaultConfig() Config {
	return Config{
		Interval:           5 * time.Second,
		Timeout:            2 * time.Second,
		UnhealthyThreshold: 3,
		HealthyThreshold:   2,
		MaxConcurrent:      16,
	}
}

type streak struct {
	successes int
	failures  int
}
type probeResult struct {
	backend *backend.Backend
	healthy bool
}

type Checker struct {
	pool    *backend.Pool
	config  Config
	client  *http.Client
	states  map[*backend.Backend]streak
	running atomic.Bool
}

func NewChecker(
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
		return nil, fmt.Errorf("maximum concurrency must be positive")
	}
	return &Checker{
		pool:   pool,
		config: config,
		client: newProbeClient(config.Timeout),
		states: make(map[*backend.Backend]streak),
	}, nil
}
func (c *Checker) Run(ctx context.Context) error {
	if !c.running.CompareAndSwap(false, true) {
		return fmt.Errorf("health check is already running")

	}
	defer c.running.Store(false)
	//cleanup(could also create a sepearte janirot function for this but not really required won't do something more customized than this)
	defer c.client.CloseIdleConnections()
	for {
		if ctx.Err() != nil {
			return nil
		}
		c.checkAll(ctx)
		timer := time.NewTimer(c.config.Interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

//Check on every single active(not required to be healthy) backend

func (c *Checker) checkAll(ctx context.Context) {
	backends := c.pool.Backends()
	if len(backends) == 0 {
		c.states = make(map[*backend.Backend]streak)
		return
	}
	workerCount := c.config.MaxConcurrent
	if workerCount > len(backends) {
		workerCount = len(backends)
	}
	jobs := make(chan *backend.Backend, len(backends))
	results := make(chan probeResult, len(backends))

	// Populate the jobs channel.
	for _, b := range backends {
		jobs <- b
	}
	close(jobs)
	var wg sync.WaitGroup //goroutines not threads
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b := range jobs {
				if ctx.Err() != nil {
					return
				}
				healthy := c.probe(ctx, b)
				results <- probeResult{
					backend: b,
					healthy: healthy,
				}
			}
		}()
	}
	wg.Wait()
	close(results)
	if ctx.Err() != nil {
		return
	}
	nextStates := make(
		map[*backend.Backend]streak,
		len(backends),
	)

	for result := range results {
		previous := c.states[result.backend]
		updated := c.applyResult(previous, result)

		nextStates[result.backend] = updated
	}

	c.states = nextStates
}

func (c *Checker) applyResult(
	state streak,
	result probeResult,
) streak {

	b := result.backend

	if result.healthy {

		state.failures = 0
		if state.successes < c.config.HealthyThreshold {
			state.successes++
		}
		if !b.IsHealthy() &&
			state.successes >= c.config.HealthyThreshold {

			b.SetHealthy(true)

			log.Printf(
				"[Health] Backend recovered: %s",
				b.Address(),
			)
		}

	} else {

		state.successes = 0

		if state.failures < c.config.UnhealthyThreshold {
			state.failures++
		}
		if b.IsHealthy() &&
			state.failures >= c.config.UnhealthyThreshold {

			b.SetHealthy(false)

			log.Printf(
				"[Health] Backend unhealthy: %s",
				b.Address(),
			)
		}
	}

	return state
}
