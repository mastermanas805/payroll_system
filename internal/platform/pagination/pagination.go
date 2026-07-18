package pagination

// Request is a shared offset-based pagination request for list endpoints.
type Request struct {
	Limit  int
	Offset int
}

// DefaultRequest returns sane defaults when a caller omits limit/offset.
func DefaultRequest() Request {
	return Request{Limit: 50, Offset: 0}
}

// Normalize clamps Limit/Offset into sane bounds.
func (r Request) Normalize() Request {
	if r.Limit <= 0 || r.Limit > 200 {
		r.Limit = 50
	}
	if r.Offset < 0 {
		r.Offset = 0
	}
	return r
}

// Response wraps a page of items with the total count available.
type Response[T any] struct {
	Items      []T `json:"items"`
	TotalCount int `json:"totalCount"`
}
