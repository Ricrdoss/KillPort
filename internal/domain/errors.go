package domain

import "errors"

var (
	ErrInvalid     = errors.New("invalid argument")
	ErrNotFound    = errors.New("process or listener not found")
	ErrPermission  = errors.New("permission denied")
	ErrUnsupported = errors.New("operation unsupported")
	ErrPartial     = errors.New("incomplete result")
	ErrTermination = errors.New("termination failed")
	ErrUnsafe      = errors.New("unsafe target")
	ErrChanged     = errors.New("process identity or listener changed")
)
