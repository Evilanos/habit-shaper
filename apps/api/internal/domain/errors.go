package domain

import (
	"errors"
	"fmt"
)

// Kind classifies an error by what the caller did wrong, not by how it should
// be rendered. The HTTP layer maps a Kind to a status code; nothing below the
// transport layer knows that status codes exist.
type Kind string

const (
	KindValidation   Kind = "VALIDATION_ERROR"
	KindUnauthorized Kind = "UNAUTHORIZED"
	KindNotFound     Kind = "NOT_FOUND"
	KindConflict     Kind = "CONFLICT"
	KindRateLimited  Kind = "RATE_LIMITED"
)

// Error is the only error type services return on purpose. Anything else that
// escapes a service is an unexpected failure and is reported as internal.
type Error struct {
	Kind    Kind
	Message string
	// Fields maps a form field to the problem with it, so a client can render
	// the message next to the input that caused it.
	Fields map[string]string
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Kind, e.Message) }

func NewValidation(fields map[string]string) *Error {
	return &Error{Kind: KindValidation, Message: "Please correct the highlighted fields", Fields: fields}
}

func NewNotFound(what string) *Error {
	return &Error{Kind: KindNotFound, Message: what + " not found"}
}

func NewConflict(message string, fields map[string]string) *Error {
	return &Error{Kind: KindConflict, Message: message, Fields: fields}
}

func NewUnauthorized(message string) *Error {
	return &Error{Kind: KindUnauthorized, Message: message}
}

// AsError unwraps err into a *Error when it is one.
func AsError(err error) (*Error, bool) {
	var de *Error
	ok := errors.As(err, &de)
	return de, ok
}

// ErrNotFound is returned by repositories when a row scoped to the caller does
// not exist. Services translate it into a user-facing NotFound.
var ErrNotFound = errors.New("not found")

// ErrDuplicate is returned by repositories on a unique-constraint violation.
var ErrDuplicate = errors.New("duplicate")
