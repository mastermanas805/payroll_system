package validate

import (
	"fmt"
	"strings"
)

// FieldError describes one invalid request field.
type FieldError struct {
	Field  string
	Reason string
}

func (e FieldError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Reason)
}

// Errors is a collection of FieldErrors satisfying the error interface, used
// so a handler can report every invalid field at once instead of failing on
// the first one.
type Errors []FieldError

func (e Errors) Error() string {
	parts := make([]string, len(e))
	for i, fe := range e {
		parts[i] = fe.Error()
	}
	return strings.Join(parts, "; ")
}

// NotBlank returns a FieldError if value is empty after trimming whitespace.
func NotBlank(field, value string) (FieldError, bool) {
	if strings.TrimSpace(value) == "" {
		return FieldError{Field: field, Reason: "must not be blank"}, true
	}
	return FieldError{}, false
}

// Positive returns a FieldError if value is <= 0.
func Positive(field string, value int64) (FieldError, bool) {
	if value <= 0 {
		return FieldError{Field: field, Reason: "must be positive"}, true
	}
	return FieldError{}, false
}
