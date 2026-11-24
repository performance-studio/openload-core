package analytics

import "errors"

var ErrRunNotFound = errors.New("run not found")
var ErrRunAlreadyArchived = errors.New("run already archived")
var ErrRunNotArchived = errors.New("run not archived")
var ErrRunNotTerminal = errors.New("run not in terminal state")
var ErrRunNotRunning = errors.New("run is not in running state")
var ErrRunCancellationFailed = errors.New("failed to cancel run")
