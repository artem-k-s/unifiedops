package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

const maxMetadataBytes = 256
const maxFieldBytes = 32

var errMetadata = errors.New("audit: invalid metadata")

// Metadata contains only enumerated values. Login requires method, ChangeRole
// requires role and ApproveAgent accepts no fields. No raw payload is retained.
type Metadata struct {
	Method string `json:"method,omitempty"`
	Role   string `json:"role,omitempty"`
}

func (m Metadata) validFor(action Action) bool {
	switch action {
	case Login:
		return m == (Metadata{Method: "password"})
	case ChangeRole:
		return m.Method == "" && (m.Role == "admin" || m.Role == "operator" || m.Role == "viewer")
	case ApproveAgent:
		return m == (Metadata{})
	}
	return false
}

// MarshalJSON also guards standalone metadata against arbitrary strings.
func (m Metadata) MarshalJSON() ([]byte, error) {
	if !m.validFor(Login) && !m.validFor(ChangeRole) && !m.validFor(ApproveAgent) {
		return nil, errMetadata
	}
	type wire Metadata
	b, err := json.Marshal(wire(m))
	if err != nil || len(b) > maxMetadataBytes {
		return nil, errMetadata
	}
	return b, nil
}

// UnmarshalJSON requires callers to supply the action through DecodeMetadata.
func (*Metadata) UnmarshalJSON([]byte) error { return errMetadata }

// DecodeMetadata accepts a single flat object with exact keys and no duplicates.
func DecodeMetadata(action Action, raw []byte) (Metadata, error) {
	if len(raw) > maxMetadataBytes {
		return Metadata{}, errMetadata
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return Metadata{}, errMetadata
	}
	var m Metadata
	if d.More() {
		key, err := d.Token()
		if err != nil {
			return Metadata{}, errMetadata
		}
		tok, err := d.Token()
		value, ok := tok.(string)
		if err != nil || !ok || value == "" || len(value) > maxFieldBytes {
			return Metadata{}, errMetadata
		}
		switch key {
		case "method":
			m.Method = value
		case "role":
			m.Role = value
		default:
			return Metadata{}, errMetadata
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return Metadata{}, errMetadata
	}
	if _, err := d.Token(); err != io.EOF || !m.validFor(action) {
		return Metadata{}, errMetadata
	}
	return m, nil
}
