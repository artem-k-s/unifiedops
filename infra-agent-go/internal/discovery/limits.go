package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxCommandBytes = 8 << 20
	maxItems        = 32768
	maxFieldBytes   = 4096
)

var errIncomplete = errors.New("incomplete or oversized inventory section")

func validFields(values ...string) bool {
	for _, v := range values {
		if len(v) > maxFieldBytes || strings.IndexByte(v, 0) >= 0 || !utf8.ValidString(v) {
			return false
		}
	}
	return true
}

type limitedOutput struct {
	buf      bytes.Buffer
	cancel   context.CancelFunc
	exceeded bool
}

func (w *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > maxCommandBytes-w.buf.Len() {
		w.exceeded = true
		w.cancel()
		return 0, errIncomplete
	}
	return w.buf.Write(p)
}

func commandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	output := limitedOutput{cancel: cancel}
	cmd.Stdout = &output
	cmd.WaitDelay = 250 * time.Millisecond
	err := runCollector(ctx, cmd)
	if output.exceeded {
		return nil, errIncomplete
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(output.buf.Bytes()) {
		return nil, errIncomplete
	}
	return output.buf.Bytes(), nil
}

// A null, truncated or over-budget array must never become a successful enumeration.
func decodeList[T any](ctx context.Context, data []byte) ([]T, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	if token, err := d.Token(); err != nil || token != json.Delim('[') {
		return nil, errIncomplete
	}
	var items []T
	for d.More() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var item T
		if len(items) >= maxItems || d.Decode(&item) != nil {
			return nil, errIncomplete
		}
		items = append(items, item)
	}
	if token, err := d.Token(); err != nil || token != json.Delim(']') {
		return nil, errIncomplete
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errIncomplete
	}
	return items, ctx.Err()
}
