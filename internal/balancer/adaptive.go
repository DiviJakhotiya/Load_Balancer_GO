package balancer

import (
	"math/rand"
	"net/http"

	"loadbalancer/internal/backend"
)

//Designing a more custom Power of Two Choices algorithm
//instead of using traditional Load Balancing
//we Randomly select 2 backends and comparing them on lowest capacity
//pick the one with the lowest capacity

type Adaptive struct{}

var _ Algorithm = (*Adaptive)(nil)

func NewAdaptive() *Adaptive {

	return &Adaptive{}
}

func (a *Adaptive) Name() string {

	return "capacity-aware-p2c"
}

func (a *Adaptive) score(b *backend.Backend) float64 {

	activeRequests := b.ActiveRequests()

	weight := b.Weight()

	return (float64(activeRequests) + 1) /
		float64(weight)
}

func (a *Adaptive) Select(
	candidates []*backend.Backend,
	_ *http.Request,
) *backend.Backend {

	n := len(candidates)
	if n == 0 {
		return nil
	}

	if n == 1 {
		return candidates[0]
	}

	firstIndex := rand.Intn(n)

	// Choose the second candidate from n-1 possibilities.
	secondIndex := rand.Intn(n - 1)

	if secondIndex >= firstIndex {
		secondIndex++
	}

	first := candidates[firstIndex]
	second := candidates[secondIndex]
	firstScore := a.score(first)
	secondScore := a.score(second)
	if secondScore < firstScore {
		return second
	}

	return first
}
