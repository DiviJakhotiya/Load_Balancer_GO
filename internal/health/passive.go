package health

import (
	"loadbalancer/internal/resilience"
	"net/http"
)

func ClassifyOutcome(statusCode int, err error) resilience.Outcome {

	if err != nil {
		return resilience.OutcomeFailure
	}

	switch statusCode {

	case http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:

		return resilience.OutcomeFailure
	}

	if statusCode >= 200 && statusCode < 400 {
		return resilience.OutcomeSuccess
	}

	return resilience.OutcomeNeutral
}
