package fetch

import "fmt"

// StatusError is an upstream shop/antibot status carried in the fetch JSON
// body (HTTP 200 from the sidecar). It is not a transport failure.
type StatusError struct {
	Status   int
	FinalURL string
	Mode     string
}

func (e *StatusError) Error() string {
	if e == nil {
		return "fetch: upstream status"
	}
	if e.FinalURL != "" {
		return fmt.Sprintf("fetch: upstream status %d for %s", e.Status, e.FinalURL)
	}
	return fmt.Sprintf("fetch: upstream status %d", e.Status)
}
