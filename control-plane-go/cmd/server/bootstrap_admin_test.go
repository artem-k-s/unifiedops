package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestBootstrapPasswordInput(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "Windows final newline", input: strings.Repeat("x", 72) + "\r\n", want: strings.Repeat("x", 72)},
		{name: "spaces are significant", input: " useful spaces here \n", want: " useful spaces here "},
		{name: "short", input: strings.Repeat("x", 15)},
		{name: "too long for bcrypt", input: strings.Repeat("x", 73) + "\n"},
		{name: "multiple lines", input: "long enough here\nsecond line"},
	} {
		t.Run(test.name, func(t *testing.T) {
			password, err := readBootstrapPassword(strings.NewReader(test.input))
			if test.want == "" {
				if err == nil {
					t.Fatal("invalid input accepted")
				}
			} else if err != nil || !bytes.Equal(password, []byte(test.want)) {
				t.Fatal("valid password was rejected or changed")
			}
		})
	}
}
