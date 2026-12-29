package balancer

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"sort"
	"sync"

	"loadbalancer/internal/backend"
	"loadbalancer/internal/session"
)

const DefaultVirtualNodes = 128

const MaxVirtualNodes = 4096

type hashNode struct {
	position uint64
	backend  *backend.Backend
}

type hashRing struct {
	nodes   []hashNode
	members map[*backend.Backend]struct{}
}

type ConsistentHash struct {
	virtualNodes int

	fallback *Adaptive

	mu   sync.RWMutex
	ring *hashRing
}

var _ Algorithm = (*ConsistentHash)(nil)

func NewConsistentHash(
	virtualNodes int,
) (*ConsistentHash, error) {

	if virtualNodes <= 0 {
		return nil, fmt.Errorf(
			"virtual node count must be positive",
		)
	}

	if virtualNodes > MaxVirtualNodes {
		return nil, fmt.Errorf(
			"virtual node count cannot exceed %d",
			MaxVirtualNodes,
		)
	}

	return &ConsistentHash{
		virtualNodes: virtualNodes,
		fallback:     NewAdaptive(),
	}, nil
}

func (c *ConsistentHash) Name() string {
	return "consistent-hash"
}

func hash64(key string) uint64 {

	digest := sha256.Sum256(
		[]byte(key),
	)

	return binary.BigEndian.Uint64(
		digest[:8],
	)
}

func (c *ConsistentHash) buildRing(
	candidates []*backend.Backend,
) *hashRing {

	nodes := make(
		[]hashNode,
		0,
		len(candidates)*c.virtualNodes,
	)

	members := make(
		map[*backend.Backend]struct{},
		len(candidates),
	)

	for _, b := range candidates {

		members[b] = struct{}{}

		for i := 0; i < c.virtualNodes; i++ {

			key := fmt.Sprintf(
				"node:%s#%d",
				b.Address(),
				i,
			)

			nodes = append(nodes, hashNode{
				position: hash64(key),
				backend:  b,
			})
		}
	}

	sort.Slice(nodes, func(i, j int) bool {

		if nodes[i].position == nodes[j].position {

			return nodes[i].backend.Address() <
				nodes[j].backend.Address()
		}

		return nodes[i].position <
			nodes[j].position
	})

	return &hashRing{
		nodes:   nodes,
		members: members,
	}
}

func (r *hashRing) matchesMembership(
	candidates []*backend.Backend,
) bool {

	if r == nil {
		return false
	}

	if len(r.members) != len(candidates) {
		return false
	}

	for _, b := range candidates {

		if _, exists := r.members[b]; !exists {
			return false
		}
	}

	return true
}

func (c *ConsistentHash) getRing(
	candidates []*backend.Backend,
) *hashRing {

	c.mu.RLock()

	cached := c.ring

	if cached.matchesMembership(candidates) {

		c.mu.RUnlock()

		return cached
	}

	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.ring.matchesMembership(candidates) {
		return c.ring
	}

	c.ring = c.buildRing(candidates)

	return c.ring
}

func (r *hashRing) lookup(
	sessionKey string,
) *backend.Backend {

	if len(r.nodes) == 0 {
		return nil
	}

	position := hash64(
		"session:" + sessionKey,
	)

	index := sort.Search(
		len(r.nodes),
		func(i int) bool {

			return r.nodes[i].position >= position
		},
	)

	if index == len(r.nodes) {
		index = 0
	}

	return r.nodes[index].backend
}

func (c *ConsistentHash) Select(
	candidates []*backend.Backend,
	r *http.Request,
) *backend.Backend {

	if len(candidates) == 0 {
		return nil
	}

	if len(candidates) == 1 {
		return candidates[0]
	}

	if r == nil {
		return c.fallback.Select(candidates, r)
	}

	sessionKey, exists := session.KeyFromContext(
		r.Context(),
	)

	if !exists {

		return c.fallback.Select(candidates, r)
	}

	ring := c.getRing(candidates)

	return ring.lookup(sessionKey)
}
