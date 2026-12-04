package discovery

import (
	"cmp"
	"context"
	"slices"
)

type Package struct {
	Name         string
	Version      string
	Architecture string
	Source       string
}

func DiscoverPackages(ctx context.Context) ([]Package, error) {
	packages, err := discoverPackages(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(packages, func(a, b Package) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Architecture, b.Architecture), cmp.Compare(a.Version, b.Version))
	})
	return slices.Compact(packages), nil
}
