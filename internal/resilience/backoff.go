package resilience

import (
	"math/rand"
	"time"
)

func ExponentialBackoff(
	attempt int,
	baseDelay time.Duration,
	maxDelay time.Duration,
) time.Duration {

	if attempt <= 0 || baseDelay <= 0 || maxDelay <= 0 {
		return 0
	}

	if baseDelay >= maxDelay {
		return maxDelay
	}

	delay := baseDelay

	for i := 1; i < attempt; i++ {
		if delay > maxDelay/2 {
			return maxDelay
		}

		delay *= 2
	}

	if delay > maxDelay {
		return maxDelay
	}

	return delay
}
func FullJitterBackoff(
	attempt int,
	baseDelay time.Duration,
	maxDelay time.Duration,
) time.Duration {

	delay := ExponentialBackoff(
		attempt,
		baseDelay,
		maxDelay,
	)

	if delay <= 0 {
		return 0
	}

	return time.Duration(rand.Int63n(int64(delay))) //to introduce jitter, so not all requests are tried at the same time solving the schuedling issue so there's not more throuput than output kind of
	//pigeonhole principle lmao
}
