package backend

import (
	"fmt"
	"sync"
)

type Pool struct {
	//RWMutex protects concurrent reads and writes
	mu       sync.RWMutex
	backends []*Backend //all the backend servers in the pool,
}

// Creating new pool
func NewPool() *Pool {
	return &Pool{
		backends: make([]*Backend, 0),
	}
}

// Adding a backend to the Pool
func (p *Pool) Add(b *Backend) error { //Add Action belongs to the(method pool)
	if b == nil {
		return fmt.Errorf("cannot add a nil backend")
	}
	if b.address == "" || b.reverseProxy == nil {
		return fmt.Errorf("backend is not initialized")
	}
	// Admission assumes a breaker and bulkhead; enforce it at the only entry
	// point into the serving path.
	if b.breaker == nil || b.bulkhead == nil {
		return fmt.Errorf("backend %s has no resilience configured", b.address)
	}
	p.mu.Lock()
	//Release the lock whenever the function returns
	defer p.mu.Unlock()
	for _, existing := range p.backends {
		if existing.Address() == b.Address() {
			return fmt.Errorf(
				"backend already exists: %s",
				b.Address(),
			)
		}
	}
	p.backends = append(p.backends, b)
	return nil
}

// Re configuring backends(removing)
func (p *Pool) Remove(address string) (*Backend, bool) {
	p.mu.Lock() //acquiring the write lock
	defer p.mu.Unlock()
	for i, b := range p.backends {
		if b.Address() == address {
			copy(
				p.backends[i:],
				p.backends[i+1:],
			)
			//reducing unused porinter at last(should probably change this)
			p.backends[len(p.backends)-1] = nil
			p.backends = p.backends[:len(p.backends)-1]
			return b, true
		}
	}
	return nil, false
}

// Finding an existing Pool
func (p *Pool) Find(address string) (*Backend, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, b := range p.backends {
		if b.Address() == address {
			return b, true
		}
	}
	return nil, false
}

//retrieving backend snap

func (p *Pool) Snapshot() []*Backend {
	p.mu.RLock()
	defer p.mu.RUnlock()
	snapshot := make([]*Backend, len(p.backends))
	copy(snapshot, p.backends)
	return snapshot
}

//retrieving backends that can currently admit a request (advisory: admission
//re-validates, so a backend may still refuse by the time it is selected)

func (p *Pool) EligibleBackends() []*Backend {
	snapshot := p.Snapshot()
	eligible := snapshot[:0]
	for _, b := range snapshot {
		if b.IsEligible() {
			eligible = append(eligible, b)
		}
	}
	clear(snapshot[len(eligible):])

	return eligible
}

// helper function Bckaned legnth(count of backends in Pool)
func (p *Pool) Len() int {

	p.mu.RLock()

	defer p.mu.RUnlock()

	return len(p.backends)
}
