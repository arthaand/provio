// Package apperr holds application-level errors that the HTTP layer maps to status codes.
// Not-found and conflict errors live in ports/repositories.
package apperr

import (
	"errors"
	"fmt"

	"sentrix/api/internal/domain/mapping"
)

var ErrInvalidInput = errors.New("invalid input")

// ValidationError carries every problem found in a batch so the client can fix them at once.
type ValidationError struct {
	Issues []mapping.Issue
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation failed: %d issue(s)", len(e.Issues))
}
