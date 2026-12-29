package ratelimit

import (
	"fmt"
	"time"
)

type SlidingWindowConfig struct {
	Limit int

	Window time.Duration

	Clients ClientConfig
}

func DefaultSlidingWindowConfig() SlidingWindowConfig {

	return SlidingWindowConfig{
		Limit:   100,
		Window:  time.Minute,
		Clients: DefaultClientConfig(),
	}
}

type slidingWindowState struct {
	timestamps []time.Time

	head int

	size int
}

type SlidingWindow struct {
	limit  int
	window time.Duration

	store *clientStore[slidingWindowState]
}

var _ Limiter = (*SlidingWindow)(nil)

func NewSlidingWindow(
	config SlidingWindowConfig,
) (*SlidingWindow, error) {

	if config.Limit <= 0 ||
		config.Limit > 100_000 {

		return nil, fmt.Errorf(
			"sliding window limit must be between 1 and 100000",
		)
	}

	if config.Window <= 0 {
		return nil, fmt.Errorf(
			"sliding window duration must be positive",
		)
	}

	if err := config.Clients.validate(); err != nil {
		return nil, err
	}

	if config.Clients.IdleTTL < config.Window {

		return nil, fmt.Errorf(
			"client idle TTL cannot be shorter than the sliding window",
		)
	}

	return &SlidingWindow{
		limit:  config.Limit,
		window: config.Window,

		store: newClientStore[slidingWindowState](
			config.Clients,
		),
	}, nil
}

func (s *SlidingWindow) Name() string {
	return "sliding-window"
}

func (s *SlidingWindow) createState(
	_ time.Time,
) slidingWindowState {

	return slidingWindowState{}
}

func (s *slidingWindowState) removeExpired(
	cutoff time.Time,
) {

	for s.size > 0 {

		oldest := s.timestamps[s.head]

		if oldest.After(cutoff) {
			break
		}

		s.timestamps[s.head] = time.Time{}

		s.head = (s.head + 1) %
			len(s.timestamps)

		s.size--
	}

	if s.size == 0 {
		s.head = 0
	}
}

func (s *slidingWindowState) grow(
	limit int,
) {

	oldCapacity := len(s.timestamps)

	newCapacity := oldCapacity * 2

	if newCapacity == 0 {
		newCapacity = 1
	}

	if newCapacity > limit {
		newCapacity = limit
	}

	newBuffer := make(
		[]time.Time,
		newCapacity,
	)

	for i := 0; i < s.size; i++ {

		index := (s.head + i) % oldCapacity

		newBuffer[i] = s.timestamps[index]
	}

	s.timestamps = newBuffer

	s.head = 0
}

func (s *slidingWindowState) push(
	now time.Time,
	limit int,
) {

	if s.size == len(s.timestamps) {
		s.grow(limit)
	}

	tail := (s.head + s.size) %
		len(s.timestamps)

	s.timestamps[tail] = now

	s.size++
}

func (s *SlidingWindow) evaluate(
	state *slidingWindowState,
	now time.Time,
) Decision {

	cutoff := now.Add(-s.window)

	state.removeExpired(cutoff)

	if state.size >= s.limit {

		oldest := state.timestamps[s.head]

		retryAfter := oldest.Add(
			s.window,
		).Sub(now)

		return Decision{
			Allowed:    false,
			Remaining:  0,
			RetryAfter: retryAfter,
			Reason:     ReasonRateExceeded,
		}
	}

	state.push(
		now,
		s.limit,
	)

	return Decision{
		Allowed:   true,
		Remaining: s.limit - state.size,
		Reason:    ReasonNone,
	}
}

func (s *SlidingWindow) Allow(
	key string,
) Decision {

	return s.store.withClient(
		key,
		s.createState,
		s.evaluate,
	)
}

func (s *SlidingWindow) Limit() int {
	return s.limit
}

func (s *SlidingWindow) Window() time.Duration {
	return s.window
}

func (s *SlidingWindow) TrackedClients() int {
	return s.store.Len()
}
