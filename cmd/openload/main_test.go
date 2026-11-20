package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCommandFromArgs(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "default serve", args: []string{"openload"}, want: "serve"},
		{name: "explicit serve", args: []string{"openload", "serve"}, want: "serve"},
		{name: "migrate", args: []string{"openload", "migrate"}, want: "migrate"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := commandFromArgs(test.args)
			assert.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestCommandFromArgsRejectsUnknownCommand(t *testing.T) {
	_, err := commandFromArgs([]string{"openload", "unknown"})
	assert.ErrorContains(t, err, "usage")
}
