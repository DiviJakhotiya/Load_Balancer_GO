package balancer

import (
	"loadbalanacer/internal/backend"
	"net/http"
)

//This file is the **ALGORITHM RUNNER** same irrespective of algorithms

type Algorithm interface {
	Name() string

	Select(
		candidates []*backend.Backend,
		request *http.Request,
	) *backend.Backend
}
