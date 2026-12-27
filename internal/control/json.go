package control

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

// Reject ambiguous fields before decoding nested RawMessages or matching Go
// fields case-insensitively. Limit depth independently of the HTTP byte limit.
func uniqueFields(dec *json.Decoder, depth int) bool {
	if depth > 64 {
		return false
	}
	tok, err := dec.Token()
	if err != nil {
		return false
	}
	switch tok {
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			k, err := dec.Token()
			name, ok := k.(string)
			if err != nil || !ok {
				return false
			}
			folded := strings.ToUpper(name)
			if seen[folded] || !uniqueFields(dec, depth+1) {
				return false
			}
			seen[folded] = true
		}
		end, err := dec.Token()
		return err == nil && end == json.Delim('}')
	case json.Delim('['):
		for dec.More() {
			if !uniqueFields(dec, depth+1) {
				return false
			}
		}
		end, err := dec.Token()
		return err == nil && end == json.Delim(']')
	default:
		return true
	}
}
func decodeStrict(w http.ResponseWriter, r *http.Request, v any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	check := json.NewDecoder(bytes.NewReader(raw))
	check.UseNumber()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err != nil || !utf8.Valid(raw) || !uniqueFields(check, 0) || dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		reject(w, 400, "invalid or ambiguous JSON request")
		return false
	}
	return true
}

func (d *Document) freezeRollout(r *Revision) error {
	if len(r.Rollout) == 0 {
		return nil
	}
	plan, err := d.plan(*r)
	if err != nil {
		return err
	}
	r.Rollout, err = json.Marshal(plan)
	return err
}
