package ratelimit

import (
	"fmt"
	"math"
	"time"
)

type TokenBucketConfig struct {
	Rate float64

	Burst int

	Clients ClientConfig
}

func DefaultTokenBucketConfig() TokenBucketConfig {

	return TokenBucketConfig{
		Rate:    100,
		Burst:   200,
		Clients: DefaultClientConfig(),
	}
}

type tokenBucketState struct {
	tokens float64

	lastRefill time.Time
}

type TokenBucket struct {
	rate  float64
	burst int

	store *clientStore[tokenBucketState]
}

var _ Limiter = (*TokenBucket)(nil)

func NewTokenBucket(
	config TokenBucketConfig,
) (*TokenBucket, error) {

	if config.Rate <= 0 ||
		math.IsNaN(config.Rate) ||
		math.IsInf(config.Rate, 0) {

		return nil, fmt.Errorf(
			"token replenishment rate must be finite and positive",
		)
	}

	if config.Burst <= 0 ||
		config.Burst > 1_000_000 {

		return nil, fmt.Errorf(
			"burst capacity must be between 1 and 1000000",
		)
	}

	if err := config.Clients.validate(); err != nil {
		return nil, err
	}

	refillSeconds :=
		float64(config.Burst) / config.Rate

	if config.Clients.IdleTTL.Seconds() <
		refillSeconds {

		return nil, fmt.Errorf(
			"client idle TTL must be at least the full bucket refill time",
		)
	}

	return &TokenBucket{
		rate:  config.Rate,
		burst: config.Burst,

		store: newClientStore[tokenBucketState](
			config.Clients,
		),
	}, nil
}

func (t *TokenBucket) Name() string {
	return "token-bucket"
}

func (t *TokenBucket) createState(
	now time.Time,
) tokenBucketState {

	return tokenBucketState{
		tokens:     float64(t.burst),
		lastRefill: now,
	}
}

func (t *TokenBucket) refill(
	state *tokenBucketState,
	now time.Time,
) {

	elapsed := now.Sub(
		state.lastRefill,
	).Seconds()

	if elapsed <= 0 {
		return
	}

	newTokens := elapsed * t.rate

	state.tokens = math.Min(
		float64(t.burst),
		state.tokens+newTokens,
	)

	state.lastRefill = now
}

func (t *TokenBucket) evaluate(
	state *tokenBucketState,
	now time.Time,
) Decision {

	t.refill(state, now)

	if state.tokens >= 1 {

		state.tokens--

		return Decision{
			Allowed: true,

			Remaining: int(
				math.Floor(state.tokens),
			),

			Reason: ReasonNone,
		}
	}

	missingTokens := 1 - state.tokens

	waitSeconds := missingTokens / t.rate

	retryAfter := time.Duration(
		math.Ceil(
			waitSeconds * float64(time.Second),
		),
	)

	if retryAfter < time.Nanosecond {
		retryAfter = time.Nanosecond
	}

	return Decision{
		Allowed:    false,
		Remaining:  0,
		RetryAfter: retryAfter,
		Reason:     ReasonRateExceeded,
	}
}

func (t *TokenBucket) Allow(
	key string,
) Decision {

	return t.store.withClient(
		key,
		t.createState,
		t.evaluate,
	)
}

func (t *TokenBucket) Rate() float64 {
	return t.rate
}

func (t *TokenBucket) Burst() int {
	return t.burst
}

func (t *TokenBucket) TrackedClients() int {
	return t.store.Len()
}
