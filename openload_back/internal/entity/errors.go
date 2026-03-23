package entity

import "errors"

var ErrRunNotFound = errors.New("run not found")

type ValidationError struct {
	Detail string
}

func (e ValidationError) Error() string {
	return e.Detail
}
