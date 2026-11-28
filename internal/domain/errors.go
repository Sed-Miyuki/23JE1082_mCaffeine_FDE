package domain

import (
	"errors"
	"fmt"
)

var (
	ErrUnauthorized = errors.New("authentication required")
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("resource not found")
	ErrConflict     = errors.New("invalid state transition")
	ErrDuplicatePO  = errors.New("a PO with this number already exists")
	ErrBadRequest   = errors.New("invalid request")
)

// ValidationError carries field-level errors blocking PO submission or save.
type ValidationError struct {
	Issues []ValidationIssue
}

func (e *ValidationError) Error() string {
	if len(e.Issues) == 0 {
		return "validation failed"
	}
	return fmt.Sprintf("validation failed: %s (%s)", e.Issues[0].Message, e.Issues[0].Field)
}
