package apperrors

import "errors"

var (
	ErrNoTasks              = errors.New("No tasks configured")
	ErrConfigNotInitialized = errors.New("Config not initialized")
)
