package scrapling

import "errors"

var (
	ErrUnavailable    = errors.New("scrapling-fetch sidecar unavailable")
	ErrUnauthorized   = errors.New("scrapling-fetch unauthorized")
	ErrEmptyURL       = errors.New("url is empty")
	ErrInvalidMode    = errors.New("mode must be http, stealth, or dynamic")
	ErrInvalidRequest = errors.New("scrapling-fetch rejected the request")
)
