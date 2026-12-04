package discovery

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const uninstallRegistryPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

func discoverPackages(ctx context.Context) ([]Package, error) {
	var packages []Package
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		installed, err := readUninstallView(ctx, view)
		if err != nil {
			return nil, err
		}
		packages = append(packages, installed...)
	}
	return packages, ctx.Err()
}

func readUninstallView(ctx context.Context, view uint32) ([]Package, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallRegistryPath, registry.ENUMERATE_SUB_KEYS|view)
	if errors.Is(err, registry.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open uninstall registry: %w", err)
	}
	defer key.Close()

	entries, err := key.ReadSubKeyNames(-1)
	if err != nil {
		return nil, fmt.Errorf("enumerate uninstall registry: %w", err)
	}
	var packages []Package
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		app, err := registry.OpenKey(key, entry, registry.QUERY_VALUE|view)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("open application registry entry: %w", err)
		}
		name, _, nameErr := app.GetStringValue("DisplayName")
		version, _, versionErr := app.GetStringValue("DisplayVersion")
		_ = app.Close()
		if errors.Is(nameErr, registry.ErrNotExist) || errors.Is(nameErr, registry.ErrUnexpectedType) {
			continue
		}
		if nameErr != nil {
			return nil, fmt.Errorf("read application name: %w", nameErr)
		}
		if versionErr != nil && !errors.Is(versionErr, registry.ErrNotExist) && !errors.Is(versionErr, registry.ErrUnexpectedType) {
			return nil, fmt.Errorf("read application version: %w", versionErr)
		}
		if name = strings.TrimSpace(name); name != "" {
			// A registry view does not prove the application's architecture.
			packages = append(packages, Package{Name: name, Version: strings.TrimSpace(version), Source: "windows-uninstall"})
		}
	}
	return packages, nil
}
