package discovery

import (
	"errors"
	"io"
	"os"
	"strings"
)

const maxProviderPasswordBytes = 16 << 10

func readProviderPassword(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("password file must be a readable regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("cannot read the password file")
	}
	defer file.Close()
	value, err := io.ReadAll(io.LimitReader(file, maxProviderPasswordBytes+1))
	if err != nil || len(value) > maxProviderPasswordBytes {
		return "", errors.New("cannot read the password file")
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(value), "\n"), "\r")
	if password == "" {
		return "", errors.New("password file is empty")
	}
	return password, nil
}
