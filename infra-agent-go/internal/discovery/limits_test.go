package discovery

import (
	"strings"
	"testing"
)

func TestInventoryListValidation(t *testing.T) {
	for _, bad := range []string{"null", "[1", "[] trailing", "[1] []", "[" + strings.Repeat("1,", maxItems) + "1]"} {
		if got, err := decodeList[int](t.Context(), []byte(bad)); err == nil || got != nil {
			t.Fatal("accepted incomplete list")
		}
	}
	if got, err := decodeList[int](t.Context(), []byte("[]")); err != nil || len(got) != 0 {
		t.Fatal("empty list rejected")
	}
	if validFields("a\x00b") || validFields("\xff") || validFields(strings.Repeat("a", maxFieldBytes+1)) {
		t.Fatal("unsafe field")
	}
}
