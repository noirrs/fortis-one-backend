package errors

import (
	"errors"
)

var (
	ErrDatabase     = errors.New("database error")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrConflict     = errors.New("conflict")
	ErrInternal     = errors.New("internal server error")
	ErrInvalidInput = errors.New("invalid or missing input")
	ErrUnexpected   = errors.New("unexpected error occurred")
	ErrInvalidQuery = errors.New("search query must be at least 3 characters long")

	// generic errors
	ErrCreateFailed    = errors.New("failed to create resource")
	ErrUpdateFailed    = errors.New("failed to update resource")
	ErrDeleteFailed    = errors.New("failed to delete resource")
	ErrGetFailed       = errors.New("failed to get resource")
	ErrInvalidObjectID = errors.New("invalid object ID")

	// module-specific errors
	ErrNotFound              = errors.New("resource not found")
	ErrPasscodeAlreadyExists = errors.New("a passcode with the same name already exists")

	// matrix grid errors
	ErrGridExpired = errors.New("grid session has expired, please generate a new one")
)
