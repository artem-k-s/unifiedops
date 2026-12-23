package audit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

type correlationKey struct{}
type correlationValue string

func generateID(reader io.Reader) (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(reader, b[:]); err != nil {
		return "", errors.New("audit: identifier generation failed")
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// validID accepts canonical, non-nil lowercase UUIDs, including existing resource IDs.
func validID(s string) bool {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' || s != strings.ToLower(s) {
		return false
	}
	raw, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	return err == nil && len(raw) == 16 && s != "00000000-0000-0000-0000-000000000000"
}

func generatedID(s string) bool {
	return validID(s) && s[14] == '4' && strings.ContainsRune("89ab", rune(s[19]))
}

// NewCorrelation starts a fresh request while preserving cancellation and deadlines.
func NewCorrelation(parent context.Context) (context.Context, error) {
	if parent == nil {
		return nil, errors.New("audit: missing parent context")
	}
	id, err := generateID(rand.Reader)
	if err != nil {
		return nil, err
	}
	return context.WithValue(parent, correlationKey{}, correlationValue(id)), nil
}

// CorrelationID retrieves only IDs installed under the private context key.
func CorrelationID(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	value, _ := ctx.Value(correlationKey{}).(correlationValue)
	id := string(value)
	if !generatedID(id) {
		return "", false
	}
	return id, true
}

// Operation links related events independently of request correlation and request_id.
type Operation struct{ id string }

// NewOperation creates a server-owned operation handle for one or more requests.
func NewOperation() (Operation, error) {
	id, err := generateID(rand.Reader)
	return Operation{id}, err
}
