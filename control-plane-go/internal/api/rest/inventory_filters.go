package rest

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func validInventorySearch(search string) bool {
	return utf8.ValidString(search) && utf8.RuneCountInString(search) <= 200 && !strings.ContainsRune(search, 0)
}

func parseInventoryPage(raw string, pageSize int) (int64, error) {
	if raw == "" {
		return 1, nil
	}
	page, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || page < 1 || (page-1) > math.MaxInt64/int64(pageSize) {
		return 0, errors.New("invalid page number")
	}
	return page, nil
}
