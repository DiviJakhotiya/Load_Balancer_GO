package routing

import (
	"fmt"
	"math/rand"
	"net/http"
	"sort"
)

type WeightedTarget struct {
	Handler http.Handler
	Weight  int64
}

type weightedEntry struct {
	handler          http.Handler
	cumulativeWeight int64
}

type TrafficSplitter struct {
	entries     []weightedEntry
	totalWeight int64
}

var _ http.Handler = (*TrafficSplitter)(nil)

func NewTrafficSplitter(
	targets []WeightedTarget,
) (*TrafficSplitter, error) {

	if len(targets) == 0 {
		return nil, fmt.Errorf(
			"traffic splitter requires at least one target",
		)
	}

	entries := make(
		[]weightedEntry,
		0,
		len(targets),
	)

	var totalWeight int64

	const maxWeight int64 = 1<<63 - 1

	for i, target := range targets {

		if target.Handler == nil {
			return nil, fmt.Errorf(
				"target %d has a nil handler",
				i,
			)
		}

		if target.Weight <= 0 {
			return nil, fmt.Errorf(
				"target %d weight must be positive",
				i,
			)
		}

		if target.Weight > maxWeight-totalWeight {
			return nil, fmt.Errorf(
				"cumulative traffic weight overflow",
			)
		}

		totalWeight += target.Weight

		entries = append(entries, weightedEntry{
			handler:          target.Handler,
			cumulativeWeight: totalWeight,
		})
	}

	return &TrafficSplitter{
		entries:     entries,
		totalWeight: totalWeight,
	}, nil
}

func (s *TrafficSplitter) Select() http.Handler {

	if len(s.entries) == 1 {
		return s.entries[0].handler
	}

	value := rand.Int63n(s.totalWeight)

	index := sort.Search(
		len(s.entries),
		func(i int) bool {

			return s.entries[i].cumulativeWeight >
				value
		},
	)

	return s.entries[index].handler
}

func (s *TrafficSplitter) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {

	handler := s.Select()

	handler.ServeHTTP(w, r)
}

func (s *TrafficSplitter) Len() int {
	return len(s.entries)
}

func (s *TrafficSplitter) TotalWeight() int64 {
	return s.totalWeight
}
