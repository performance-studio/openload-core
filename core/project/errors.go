package project

import "errors"

var ErrNotFound = errors.New("project not found")
var ErrServiceNotFound = errors.New("service not found")

type ValidationError struct {
	Detail string
}

func (e ValidationError) Error() string {
	return e.Detail
}
