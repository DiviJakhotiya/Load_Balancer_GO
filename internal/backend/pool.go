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

func NewPool() *Pool {
	return &Pool{
		backends: make([]*Backend, 0),
	}
}
func (p *Pool) Add(b *Backend) error { //Add Action belongs to the(method pool)
	if b == nil {
		return fmt.Errorf("cannot add a nil backend")
	}
	if b.address == "" || b.reverseProxy == nil {
		return fmt.Errorf("backend is not initialized")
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

// Re configuring backends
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
