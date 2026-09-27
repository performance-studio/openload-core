package analytics

import "errors"

var ErrRunNotFound = errors.New("run not found")
var ErrRunAlreadyArchived = errors.New("run already archived")
var ErrRunNotArchived = errors.New("run not archived")
var ErrRunNotTerminal = errors.New("run not in terminal state")
