package discovery

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const uninstallRegistryPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

func discoverPackages(ctx context.Context) ([]Package, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var packages []Package
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		installed, err := readUninstallView(ctx, view)
		if err != nil {
			return nil, err
		}
		if len(installed) > maxItems-len(packages) {
			return nil, errIncomplete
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

	// RegEnumKeyEx requires the same thread for the entire enumeration.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var packages []Package
	var keyName [256]uint16
	var scratch [2 * (maxFieldBytes + 1)]byte
	total := 0
	for index := uint32(0); ; index++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n := uint32(len(keyName))
		err := syscall.RegEnumKeyEx(syscall.Handle(key), index, &keyName[0], &n, nil, nil, nil, nil)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			break
		}
		if err != nil || index >= maxItems {
			return nil, errIncomplete
		}
		entry := syscall.UTF16ToString(keyName[:n])
		app, err := registry.OpenKey(key, entry, registry.QUERY_VALUE|view)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("open application registry entry: %w", err)
		}
		name, nameErr := registryText(app, "DisplayName", scratch[:])
		version, versionErr := registryText(app, "DisplayVersion", scratch[:])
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
			total += len(name) + len(version)
			if total > maxCommandBytes {
				return nil, errIncomplete
			}
			packages = append(packages, Package{Name: name, Version: strings.TrimSpace(version), Source: "windows-uninstall"})
		}
	}
	return packages, nil
}

func registryText(key registry.Key, field string, buf []byte) (string, error) {
	n, kind, err := key.GetValue(field, buf)
	if err != nil {
		return "", err
	}
	if kind != registry.SZ && kind != registry.EXPAND_SZ {
		return "", registry.ErrUnexpectedType
	}
	if n%2 != 0 {
		return "", errIncomplete
	}
	chars := make([]uint16, n/2)
	for i := range chars {
		chars[i] = binary.LittleEndian.Uint16(buf[2*i:])
	}
	value := syscall.UTF16ToString(chars)
	if !validFields(value) {
		return "", errIncomplete
	}
	return value, nil
}
