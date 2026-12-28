package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"

	"loadbalancer/internal/resilience"
)

type OutcomeClassifier func(
	statusCode int,
	err error,
) resilience.Outcome

type permitContextKey struct{}

type resilientTransport struct {
	base     http.RoundTripper
	retry    *resilience.Retry
	classify OutcomeClassifier
}

func (b *Backend) ConfigureResilience(
	circuitConfig resilience.CircuitConfig,
	retryConfig resilience.RetryConfig,
	maxConcurrent int,
	classifier OutcomeClassifier,
) error {

	if classifier == nil {
		return fmt.Errorf("outcome classifier cannot be nil")
	}

	if b.reverseProxy == nil {
		return fmt.Errorf("reverse proxy is not initialized")
	}

	if b.breaker != nil || b.bulkhead != nil {
		return fmt.Errorf("resilience already configured")
	}

	breaker, err := resilience.NewCircuitBreaker(circuitConfig)

	if err != nil {
		return err
	}

	retry, err := resilience.NewRetry(retryConfig)

	if err != nil {
		return err
	}

	bulkhead, err := resilience.NewBulkhead(maxConcurrent)

	if err != nil {
		return err
	}

	baseTransport := b.reverseProxy.Transport

	if baseTransport == nil {
		baseTransport = http.DefaultTransport
	}

	b.breaker = breaker
	b.bulkhead = bulkhead

	b.reverseProxy.Transport = &resilientTransport{
		base:     baseTransport,
		retry:    retry,
		classify: classifier,
	}

	return nil
}

func (t *resilientTransport) RoundTrip(
	req *http.Request,
) (*http.Response, error) {

	permit, _ := req.Context().
		Value(permitContextKey{}).(*resilience.Permit)

	var response *http.Response
	var err error

	if permit != nil &&
		!permit.IsTrial() &&
		isReplayable(req) {

		err = t.retry.Do(
			req.Context(),
			func(ctx context.Context) (bool, error) {

				response, err = t.base.RoundTrip(
					req.Clone(ctx),
				)

				if err == nil {
					return false, nil
				}

				return isRetryableTransportError(err), err
			},
		)

	} else {

		response, err = t.base.RoundTrip(req)
	}

	if permit != nil {

		switch {

		case req.Context().Err() != nil:

			permit.Done(resilience.OutcomeNeutral)

		case err != nil:

			permit.Done(t.classify(0, err))

		case response != nil:

			permit.Done(
				t.classify(response.StatusCode, nil),
			)

		default:

			permit.Done(resilience.OutcomeNeutral)
		}
	}

	return response, err
}

func isReplayable(req *http.Request) bool {

	if req.Method != http.MethodGet &&
		req.Method != http.MethodHead {

		return false
	}

	if req.Body != nil && req.Body != http.NoBody {
		return false
	}

	if req.Header.Get("Upgrade") != "" {
		return false
	}

	return true
}

func isRetryableTransportError(err error) bool {

	if errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) {

		return true
	}

	var networkError net.Error

	return errors.As(err, &networkError)
}

func (b *Backend) CircuitState() resilience.CircuitState {

	if b.breaker == nil {
		return resilience.CircuitClosed
	}

	return b.breaker.State()
}

func (b *Backend) IsSaturated() bool {

	return b.bulkhead != nil &&
		b.bulkhead.IsSaturated()
}
