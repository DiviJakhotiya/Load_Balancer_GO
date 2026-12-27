package health

import (
	"context"
	"io"
	"loadbalancer/internal/backend"
	"net/http"
	"net/url"
	"time"
)

func newProbeClient(timeout time.Duration) *http.Client {
	transport := &http.Transport{
		Proxy:                 nil,
		MaxIdleConns:          128,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		DisableCompression:    true, // Don't think is inherentaly required
		ForceAttemptHTTP2:     true,
	}

	return &http.Client{

		Transport: transport,
		Timeout:   timeout,

		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {

			return http.ErrUseLastResponse
		},
	}
}

func (c *Checker) probe(
	ctx context.Context,
	b *backend.Backend,
) bool {

	target, err := url.Parse(b.Address())

	if err != nil {
		return false
	}

	target.Path = "/health"

	target.RawPath = ""
	target.RawQuery = ""
	target.ForceQuery = false
	target.Fragment = ""

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		target.String(),
		nil,
	)

	if err != nil {
		return false
	}
	request.Header.Set(
		"User-Agent",
		"LoadBalancerGO-HealthChecker/1.0",
	)
	response, err := c.client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	_, _ = io.Copy(
		io.Discard,
		io.LimitReader(response.Body, 4096),
	)

	return response.StatusCode == http.StatusOK
}
