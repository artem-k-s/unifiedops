//go:build !linux && !windows

package discovery

import (
	"context"
	"errors"
)

func discoverPackages(context.Context) ([]Package, error) {
	return nil, errors.New("package inventory is unsupported on this platform")
}
