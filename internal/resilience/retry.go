package resilience

import (
	"context"
	"fmt"
	"time"
)

type RetryConfig struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	Jitter      bool
}

func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   100 * time.Millisecond,
		MaxDelay:    2 * time.Second,
		Jitter:      true,
	}
}

type RetryOperation func(
	ctx context.Context,
) (retryable bool, err error)

type Retry struct {
	config RetryConfig
}

func NewRetry(config RetryConfig) (*Retry, error) {

	if config.MaxAttempts <= 0 {
		return nil, fmt.Errorf(
			"maximum attempts must be positive",
		)
	}

	if config.BaseDelay <= 0 {
		return nil, fmt.Errorf(
			"base delay must be positive",
		)
	}

	if config.MaxDelay < config.BaseDelay {
		return nil, fmt.Errorf(
			"maximum delay cannot be less than base delay",
		)
	}

	return &Retry{
		config: config,
	}, nil
}

func (r *Retry) Do(
	ctx context.Context,
	operation RetryOperation,
) error {

	if operation == nil {
		return fmt.Errorf("retry operation cannot be nil")
	}
	for attempt := 1; attempt <= r.config.MaxAttempts; attempt++ {

		if err := ctx.Err(); err != nil {
			return err
		}

		retryable, err := operation(ctx)

		if err == nil {
			return nil
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if !retryable || attempt == r.config.MaxAttempts {
			return err
		}

		delay := r.calculateDelay(attempt)

		if err := waitForRetry(ctx, delay); err != nil {
			return err
		}
	}

	return fmt.Errorf("retry attempts exhausted")
}
func (r *Retry) calculateDelay(attempt int) time.Duration {

	if r.config.Jitter {
		return FullJitterBackoff(
			attempt,
			r.config.BaseDelay,
			r.config.MaxDelay,
		)
	}

	return ExponentialBackoff(
		attempt,
		r.config.BaseDelay,
		r.config.MaxDelay,
	)
}
func waitForRetry(
	ctx context.Context,
	delay time.Duration,
) error {

	timer := time.NewTimer(delay)

	defer timer.Stop()

	select {

	case <-ctx.Done():
		return ctx.Err()

	case <-timer.C:
		return ctx.Err()
	}
}
