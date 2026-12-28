package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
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

func decodePlan(raw json.RawMessage) (Plan, error) {
	var plan Plan
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&plan) != nil || dec.Decode(new(any)) != io.EOF || len(plan.Stages) == 0 {
		return plan, errors.New("invalid rollout, provide a nonempty list of stages with known fields")
	}
	return plan, nil
}

func (d *Document) freezeRollout(r *Revision) error {
	return d.freezeRolloutAt(r, time.Now())
}

func (d *Document) freezeRolloutAt(r *Revision, now time.Time) error {
	if len(r.Rollout) == 0 {
		return nil
	}
	plan, err := decodePlan(r.Rollout)
	if err != nil {
		return err
	}
	// Preserve key presence here, including explicit nulls that typed decoding drops.
	var input struct {
		Stages   []struct{ Devices, Selector json.RawMessage }
		Schedule json.RawMessage
	}
	if err := json.Unmarshal(r.Rollout, &input); err != nil {
		return err
	}
	if input.Schedule != nil && (plan.Schedule == nil || gate(plan.Schedule, now) == "expired") {
		return errors.New("provide a schedule with a usable future interval")
	}
	for i, src := range input.Stages {
		st := &plan.Stages[i]
		if (src.Devices == nil) == (src.Selector == nil) || st.Devices == nil && st.Selector == nil {
			return fmt.Errorf("stage %d requires exactly one of devices or selector", i+1)
		}
		if sel := st.Selector; sel != nil {
			if !sel.valid() {
				return fmt.Errorf("stage %d requires a department or group selector with a lowercase slug", i+1)
			}
			st.Devices = d.resolveSelector(r.Target, *sel)
			if len(st.Devices) == 0 {
				return fmt.Errorf("stage %d %s %q has no eligible %s devices", i+1, sel.Kind, sel.Name, r.Target)
			}
		}
	}
	if err := d.validatePlan(r.Target, plan); err != nil {
		return err
	}
	r.Rollout, err = json.Marshal(plan)
	return err
}
