package sequence

import "errors"

var (
	ErrSequenceNotFound = errors.New("sequence not found")
	ErrInvalidName      = errors.New("sequence name is required")
	ErrInvalidSteps     = errors.New("sequence must have at least one step")
	ErrDuplicateID      = errors.New("sequence id already exists")
)
