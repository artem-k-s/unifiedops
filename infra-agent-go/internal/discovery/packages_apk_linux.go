package discovery

import (
	"bufio"
	"context"
	"errors"
	"io"
)

const maxAPKDatabaseBytes = 64 << 20

func parseAPK(database io.Reader) ([]Package, error) {
	return parseAPKContext(context.Background(), database)
}

func parseAPKContext(ctx context.Context, database io.Reader) ([]Package, error) {
	limited := &io.LimitedReader{R: database, N: maxAPKDatabaseBytes + 1}
	records := bufio.NewScanner(limited)
	records.Buffer(make([]byte, 4096), 1<<20)
	var packages []Package
	var current Package
	hasRecord := false
	add := func() error {
		if !hasRecord {
			return nil
		}
		if current.Name == "" || current.Version == "" {
			return errors.New("incomplete apk package database record")
		}
		if len(packages) >= maxItems || !validFields(current.Name, current.Version, current.Architecture) {
			return errIncomplete
		}
		current.Source = "apk"
		packages = append(packages, current)
		current, hasRecord = Package{}, false
		return nil
	}
	for records.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := records.Text()
		if line == "" {
			if err := add(); err != nil {
				return nil, err
			}
			continue
		}
		if len(line) < 2 || line[1] != ':' {
			return nil, errors.New("unexpected apk package database record format")
		}
		hasRecord = true
		switch line[0] {
		case 'P':
			current.Name = line[2:]
		case 'V':
			current.Version = line[2:]
		case 'A':
			current.Architecture = line[2:]
		}
	}
	if err := records.Err(); err != nil {
		return nil, err
	}
	if limited.N == 0 {
		return nil, errors.New("apk package database exceeds the size limit")
	}
	if err := add(); err != nil {
		return nil, err
	}
	return packages, nil
}
