package domain

import "errors"

var (
	ErrInvalidInput    = errors.New("invalid input")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrProjectNotFound = errors.New("project not found")
	ErrSlugConflict    = errors.New("project slug already exists")
	ErrKeyNotFound     = errors.New("api key not found")
	ErrKeyInvalid      = errors.New("api key is invalid or revoked")
)
