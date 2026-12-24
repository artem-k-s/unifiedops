package discovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func discoverPackages(ctx context.Context) ([]Package, error) {
	queries := []struct {
		command string
		args    []string
		parse   func(string) ([]Package, error)
	}{
		{
			command: "dpkg-query",
			args:    []string{"-W", "-f=${db:Status-Status}\\t${Package}\\t${Version}\\t${Architecture}\\n"},
			parse:   parseDPKG,
		},
		{
			command: "rpm",
			args:    []string{"-qa", "--queryformat", "%{NAME}\\t%{EPOCHNUM}\\t%{VERSION}-%{RELEASE}\\t%{ARCH}\\n"},
			parse:   parseRPM,
		},
	}

	var packages []Package
	foundManager := false
	for _, query := range queries {
		path, err := exec.LookPath(query.command)
		if errors.Is(err, exec.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", query.command, err)
		}
		foundManager = true
		output, err := commandOutput(ctx, path, query.args...)
		if err != nil {
			return nil, fmt.Errorf("query %s: %w", query.command, err)
		}
		installed, err := query.parse(string(output))
		if err != nil {
			return nil, err
		}
		if len(installed) > maxItems-len(packages) {
			return nil, errIncomplete
		}
		packages = append(packages, installed...)
	}
	apk, err := os.Open("/lib/apk/db/installed")
	switch {
	case err == nil:
		defer apk.Close()
		foundManager = true
		installed, err := parseAPKContext(ctx, apk)
		if err != nil {
			return nil, err
		}
		if len(installed) > maxItems-len(packages) {
			return nil, errIncomplete
		}
		packages = append(packages, installed...)
	case !errors.Is(err, os.ErrNotExist):
		return nil, fmt.Errorf("open apk package database: %w", err)
	}
	if !foundManager {
		return nil, errors.New("no supported package manager found")
	}
	return packages, ctx.Err()
}

func parseDPKG(output string) ([]Package, error) {
	var packages []Package
	for line := range strings.SplitSeq(strings.TrimRight(output, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 5)
		if len(fields) != 4 || !validFields(fields...) {
			return nil, errors.New("unexpected dpkg-query record format")
		}
		switch fields[0] {
		case "not-installed", "config-files", "half-installed", "unpacked", "half-configured", "triggers-awaited", "triggers-pending":
			continue
		case "installed":
			if fields[1] == "" || fields[2] == "" || fields[3] == "" || len(packages) >= maxItems {
				return nil, errIncomplete
			}
			packages = append(packages, Package{
				Name: fields[1], Version: fields[2], Architecture: fields[3], Source: "dpkg",
			})
		default:
			return nil, errIncomplete
		}
	}
	return packages, nil
}

func parseRPM(output string) ([]Package, error) {
	var packages []Package
	for line := range strings.SplitSeq(strings.TrimRight(output, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 5)
		if len(fields) != 4 || !validFields(fields...) {
			return nil, errors.New("unexpected rpm record format")
		}
		name, epoch, version, architecture := fields[0], fields[1], fields[2], fields[3]
		if name == "gpg-pubkey" {
			continue
		}
		if name == "" || version == "" || architecture == "" || len(packages) >= maxItems {
			return nil, errIncomplete
		}
		if epoch != "" && epoch != "0" && epoch != "(none)" {
			version = epoch + ":" + version
			if !validFields(version) {
				return nil, errIncomplete
			}
		}
		packages = append(packages, Package{
			Name: name, Version: version, Architecture: architecture, Source: "rpm",
		})
	}
	return packages, nil
}
