package ratelimit

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type RejectionReason uint8

const (
	ReasonNone RejectionReason = iota
	ReasonRateExceeded
	ReasonCapacityExceeded
	ReasonInvalidKey
)

type Decision struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
	Reason     RejectionReason
}

type Limiter interface {
	Allow(key string) Decision
	Name() string
}

const MaxKeyBytes = 256

type ClientConfig struct {
	MaxKeys int

	IdleTTL time.Duration
}

func DefaultClientConfig() ClientConfig {
	return ClientConfig{
		MaxKeys: 10000,
		IdleTTL: 10 * time.Minute,
	}
}

func (c ClientConfig) validate() error {

	if c.MaxKeys <= 0 {
		return fmt.Errorf(
			"maximum client count must be positive",
		)
	}

	if c.IdleTTL < time.Second ||
		c.IdleTTL > 365*24*time.Hour {

		return fmt.Errorf(
			"client idle TTL must be between one second and one year",
		)
	}

	return nil
}

type clientEntry[T any] struct {
	state    T
	lastSeen time.Time
}

type clientStore[T any] struct {
	mu sync.Mutex

	clients map[string]*clientEntry[T]

	config ClientConfig

	nextCleanup     time.Time
	cleanupInterval time.Duration
}

func newClientStore[T any](
	config ClientConfig,
) *clientStore[T] {

	interval := config.IdleTTL / 2

	if interval < time.Second {
		interval = time.Second
	}

	if interval > time.Minute {
		interval = time.Minute
	}

	return &clientStore[T]{
		clients: make(
			map[string]*clientEntry[T],
		),

		config:          config,
		cleanupInterval: interval,
	}
}

func (s *clientStore[T]) cleanupLocked(
	now time.Time,
) {

	for key, entry := range s.clients {

		if now.Sub(entry.lastSeen) >=
			s.config.IdleTTL {

			delete(s.clients, key)
		}
	}

	s.nextCleanup = now.Add(
		s.cleanupInterval,
	)
}

func (s *clientStore[T]) withClient(
	key string,
	create func(time.Time) T,
	operation func(*T, time.Time) Decision,
) Decision {

	if key == "" || len(key) > MaxKeyBytes {

		return Decision{
			Allowed: false,
			Reason:  ReasonInvalidKey,
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()

	if !now.Before(s.nextCleanup) {
		s.cleanupLocked(now)
	}

	entry, exists := s.clients[key]

	if !exists {

		if len(s.clients) >= s.config.MaxKeys {

			return Decision{
				Allowed: false,
				Reason:  ReasonCapacityExceeded,

				RetryAfter: s.nextCleanup.Sub(now),
			}
		}

		entry = &clientEntry[T]{
			state:    create(now),
			lastSeen: now,
		}

		s.clients[strings.Clone(key)] = entry
	}

	entry.lastSeen = now

	return operation(
		&entry.state,
		now,
	)
}

func (s *clientStore[T]) Len() int {

	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.clients)
}
