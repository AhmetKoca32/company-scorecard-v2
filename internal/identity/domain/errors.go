// Package domain holds the identity rules; it imports only the standard library.
package domain

import "errors"

// Input and policy errors. They carry no user data.
var (
	ErrInvalidEmail    = errors.New("identity: invalid e-mail")
	ErrInvalidPassword = errors.New("identity: invalid password")
	ErrInvalidRole     = errors.New("identity: invalid role")
	ErrInvalidName     = errors.New("identity: invalid name")
)
