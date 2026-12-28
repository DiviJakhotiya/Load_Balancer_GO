package resilience

import (
	"context"
	"fmt"
	"sync/atomic"
)

type Bulkhead struct {
	semaphore chan struct{}
}

type BulkheadPermit struct {
	bulkhead *Bulkhead
	released atomic.Bool
}

func NewBulkhead(maxConcurrent int) (*Bulkhead, error) {

	if maxConcurrent <= 0 {
		return nil, fmt.Errorf(
			"maximum concurrency must be positive",
		)
	}

	return &Bulkhead{
		semaphore: make(chan struct{}, maxConcurrent),
	}, nil
}

func (b *Bulkhead) TryAcquire() (*BulkheadPermit, bool) {

	select {

	case b.semaphore <- struct{}{}:

		return &BulkheadPermit{
			bulkhead: b,
		}, true

	default:

		return nil, false
	}
}

func (b *Bulkhead) Acquire(
	ctx context.Context,
) (*BulkheadPermit, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	select {

	case b.semaphore <- struct{}{}:

		if err := ctx.Err(); err != nil {
			<-b.semaphore
			return nil, err
		}

		return &BulkheadPermit{
			bulkhead: b,
		}, nil

	case <-ctx.Done():

		return nil, ctx.Err()
	}
}

func (p *BulkheadPermit) Release() {

	if p == nil || p.bulkhead == nil {
		return
	}

	if !p.released.CompareAndSwap(false, true) {
		return
	}

	<-p.bulkhead.semaphore
}

func (b *Bulkhead) Capacity() int {
	return cap(b.semaphore)
}

func (b *Bulkhead) InFlight() int {
	return len(b.semaphore)
}

func (b *Bulkhead) Available() int {
	return cap(b.semaphore) - len(b.semaphore)
}

func (b *Bulkhead) IsSaturated() bool {
	return len(b.semaphore) == cap(b.semaphore)
}
