package planner

import "strings"

// AppError is the base for errors that map to an HTTP status and a user-visible message.
type AppError struct {
	Status int
	Msg    string
}

func (e *AppError) Error() string { return e.Msg }

// ValidationError carries field -> messages (status 422).
type ValidationError struct{ Errors map[string][]string }

func (e *ValidationError) Error() string { return strings.Join(e.Messages(), " ") }

// Messages lists every message (map order is not stable, so fields are sorted by name).
func (e *ValidationError) Messages() []string {
	keys := make([]string, 0, len(e.Errors))
	for k := range e.Errors {
		keys = append(keys, k)
	}
	sortStrings(keys)
	var out []string
	for _, k := range keys {
		out = append(out, e.Errors[k]...)
	}
	return out
}

// NewValidation builds a ValidationError with a single field message.
func NewValidation(field, message string) *ValidationError {
	return &ValidationError{Errors: map[string][]string{field: {message}}}
}

// ConflictError is a 409 (duplicate name, etc.).
type ConflictError struct{ Msg string }

func (e *ConflictError) Error() string { return e.Msg }

// AuthError is 401 by default (wrong login, too many attempts uses 429).
type AuthError struct {
	Msg    string
	Status int
}

func (e *AuthError) Error() string { return e.Msg }

func NewAuthError(msg string, status ...int) *AuthError {
	st := 401
	if len(status) > 0 {
		st = status[0]
	}
	return &AuthError{Msg: msg, Status: st}
}

// NotFound is a 404.
type NotFound struct{ Msg string }

func (e *NotFound) Error() string {
	if e.Msg == "" {
		return "مورد درخواستی پیدا نشد."
	}
	return e.Msg
}

// StatusOfError returns the HTTP status for known error types (0 = not an AppError family).
func StatusOfError(err error) int {
	switch e := err.(type) {
	case *AppError:
		return e.Status
	case *ValidationError:
		return 422
	case *ConflictError:
		return 409
	case *AuthError:
		return e.Status
	case *NotFound:
		return 404
	}
	return 0
}

// ErrorMessages returns the user-visible lines for an error.
func ErrorMessages(err error) []string {
	if v, ok := err.(*ValidationError); ok {
		return v.Messages()
	}
	return []string{err.Error()}
}

// Must panics with err when it is not nil; the HTTP layer turns known error types into proper pages.
func Must(err error) {
	if err != nil {
		panic(err)
	}
}
