package models

import "errors"

var (
	ErrNotFound         = errors.New("not found")
	ErrAlreadyExists    = errors.New("already exists")
	ErrInvalidInput     = errors.New("invalid input")
	ErrInvalidCreds     = errors.New("invalid credentials")
	ErrForbidden        = errors.New("forbidden")
	ErrNotTeamMember    = errors.New("user is not a member of the team")
	ErrEmailUnavailable = errors.New("email service temporarily unavailable")
)

type ErrorResponse struct {
	Error string `json:"error"`
}

func NewErrorResponse(err error) ErrorResponse {
	return ErrorResponse{Error: err.Error()}
}
