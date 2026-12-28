package backend

//provides context to the main about all the instances running
//to make better decisions about th e scheduling
import (
	"fmt"
	"loadbalancer/internal/proxy"
	"loadbalancer/internal/resilience"
	"net/http"
	"net/http/httputil"
	"sync"
	"sync/atomic"
	"time"
)

type Backend struct {
	address      string
	weight       int
	reverseProxy *httputil.ReverseProxy //IMO making a custom proxy for this would be way too much
	// From OS pov very interesting these are atomic Booleans unaffected by context switches, like atomic checkes for threads
	healthy        atomic.Bool //healthcheck
	activeRequests atomic.Int64
	passiveUntil   atomic.Pointer[time.Time]
	StateMu        sync.Mutex
	state          State // to make the check and use atomic, or to be more specific make it execute under the same critical section
	breaker        *resilience.CircuitBreaker
	bulkhead       *resilience.Bulkhead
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
		state:        StateInitializing,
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

// func (b *Backend) SetHealthy(healthy bool) {
// 	b.healthy.Store(healthy)
// }
// ServeHTTP admits and forwards an incoming HTTP request.

func (b *Backend) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	if !b.tryAcquire() {

		http.Error(w, "Backend unavailable", http.StatusServiceUnavailable)
		return
	}
	defer b.release()
	b.reverseProxy.ServeHTTP(w, r)
}

// func (b *Backend) EjectFor(duration time.Duration) {
// 	deadline := time.Now().Add(duration)
// 	b.passiveUntil.Store(&deadline)
// }

func (b *Backend) IsPassivelyEjected() bool {
	deadline := b.passiveUntil.Load()
	if deadline == nil {
		return false
	}
	return time.Now().Before(*deadline)
}

// func (b *Backend) IsEligible() bool {
// 	return b.IsHealthy() && !b.IsPassivelyEjected()
// }

func (b *Backend) SetOutcomeObserver(
	observer func(statusCode int, err error),
) {

	if observer == nil {
		return
	}

	previousModifyResponse := b.reverseProxy.ModifyResponse

	b.reverseProxy.ModifyResponse = func(
		response *http.Response,
	) error {
		if previousModifyResponse != nil {

			if err := previousModifyResponse(response); err != nil {
				return err
			}
		}

		observer(response.StatusCode, nil)

		return nil
	}
	previousErrorHandler := b.reverseProxy.ErrorHandler

	b.reverseProxy.ErrorHandler = func(
		w http.ResponseWriter,
		r *http.Request,
		err error,
	) {

		if r.Context().Err() == nil {
			observer(0, err)
		}
		if previousErrorHandler != nil {

			previousErrorHandler(w, r, err)

			return
		}

		http.Error(
			w,
			"Bad Gateway",
			http.StatusBadGateway,
		)
	}
}
