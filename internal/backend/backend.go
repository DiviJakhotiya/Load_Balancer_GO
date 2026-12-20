package backend

//provides context to the main about all the instances running
//to make better decisions about th e scheduling
import (
	"fmt"
	"loadbalancer/internal/proxy"
	"net/http"
	"net/http/httputil"
	"sync/atomic"
)

type Backend struct {
	address      string
	weight       int
	reverseProxy *httputil.ReverseProxy //IMO making a custom proxy for this would be way too much
	// From OS pov very interesting these are atomic Booleans unaffected by context switches, like atomic checkes for threads
	healthy        atomic.Bool //healthcheck
	activeRequests atomic.Int64
}

func New(address string, weight int) (*Backend, error) {
	if weight <= 0 {
		return nil, fmt.Errorf(
			"backend weight must be positive, got %d",
			weight,
		)
	}

	reverseProxy, err := proxy.NewHTTPProxy(address)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to initialize backend %s: %w",
			address,
			err,
		)
	}

	b := &Backend{
		address:      address,
		weight:       weight,
		reverseProxy: reverseProxy,
	}
	b.healthy.Store(true)
	b.activeRequests.Store(0)

	return b, nil
}

// essentially getters and setters obsfucation

func (b *Backend) Address() string {
	return b.address
}

func (b *Backend) Weight() int {
	return b.weight
}
func (b *Backend) IsHealthy() bool {
	return b.healthy.Load()
}
func (b *Backend) SetHealthy(healthy bool) {
	b.healthy.Store(healthy)
}
func (b *Backend) ActiveRequests() int64 {
	return b.activeRequests.Load()
}
func (b *Backend) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Atomically increment the active request counter.
	// Multiple requests may start concurrently.
	// Using Add(1) prevents lost updates.
	b.activeRequests.Add(1)

	// Schedule a decrement when this function exits.
	//
	// defer ensures that the active request counter is
	// decremented whether the proxy succeeds, returns
	// after an error, or unwinds due to a panic.
	//
	// Without defer, requests that exit unexpectedly
	// could leave the counter permanently inflated.
	defer b.activeRequests.Add(-1)

	// Delegate the actual HTTP forwarding operation
	// to our existing reverse proxy.
	//
	// The reverse proxy handles:
	// - Request rewriting
	// - Forwarding headers
	// - Upstream communication
	// - Response forwarding
	// - Upstream error handling
	b.reverseProxy.ServeHTTP(w, r)
}
