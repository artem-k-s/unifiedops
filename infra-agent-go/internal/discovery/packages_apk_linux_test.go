package discovery

import (
	"slices"
	"strings"
	"testing"
)

func TestParseAPKReadsPackageIdentity(t *testing.T) {
	input := "\nC:Q1test\nP:lib-example\nV:3.1-r2\nA:x86_64\nF:/tmp/fixture\nR:example\n\nP:helper\nV:1"
	got, err := parseAPK(strings.NewReader(input))
	want := []Package{
		{Name: "lib-example", Version: "3.1-r2", Architecture: "x86_64", Source: "apk"},
		{Name: "helper", Version: "1", Source: "apk"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("unexpected apk package list: %+v (%v)", got, err)
	}
	if empty, err := parseAPK(strings.NewReader("\n")); err != nil || len(empty) != 0 {
		t.Fatalf("unexpected empty apk list: %+v (%v)", empty, err)
	}
}

func TestParseAPKRejectsInvalidOrTruncatedRecords(t *testing.T) {
	for _, input := range []string{
		"P:first\nV:1\n\nP:truncated", "P:no-version\nA:x86_64\n", "incomplete header", "A:x86_64\n",
	} {
		if got, err := parseAPK(strings.NewReader(input)); err == nil || len(got) != 0 {
			t.Fatalf("accepted partial apk database: %+v (%v)", got, err)
		}
	}
}
