package discovery

import (
	"slices"
	"testing"
)

func TestParseInstalledPackages(t *testing.T) {
	tests := []struct {
		name  string
		parse func(string) ([]Package, error)
		input string
		want  []Package
	}{
		{
			name:  "dpkg skips removed and unpacked packages",
			parse: parseDPKG,
			input: "installed\tlibexample\t2:1.0-1\tamd64\n" +
				"config-files\tremoved\t1.0\tamd64\n" +
				"unpacked\tpartial\t2.0\tarm64\n" +
				"installed\tlibexample\t2:1.0-1\ti386\n",
			want: []Package{
				{Name: "libexample", Version: "2:1.0-1", Architecture: "amd64", Source: "dpkg"},
				{Name: "libexample", Version: "2:1.0-1", Architecture: "i386", Source: "dpkg"},
			},
		},
		{
			name:  "rpm preserves an explicit epoch and excludes repository keys",
			parse: parseRPM,
			input: "example\t2\t3.1-7.el9\tx86_64\nexample-data\t0\t3.1-7.el9\tnoarch\ngpg-pubkey\t0\t1-2\t(none)\n",
			want: []Package{
				{Name: "example", Version: "2:3.1-7.el9", Architecture: "x86_64", Source: "rpm"},
				{Name: "example-data", Version: "3.1-7.el9", Architecture: "noarch", Source: "rpm"},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.parse(tc.input)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("got %+v (%v), want %+v", got, err, tc.want)
			}
			if got, err = tc.parse(""); err != nil || len(got) != 0 {
				t.Fatalf("unexpected empty result: %+v (%v)", got, err)
			}
			if _, err := tc.parse("incomplete record"); err == nil {
				t.Fatal("accepted a malformed record")
			}
		})
	}
}
