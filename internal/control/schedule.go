package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

type Schedule struct {
	NotBefore *time.Time `json:"notBefore,omitempty"`
	Windows   []Window   `json:"windows,omitempty"`
}

type Window struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// time.Parse alone accepts fractions and some out-of-range zone offsets.
var wholeSecond = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

func instant(raw json.RawMessage) (time.Time, error) {
	var value string
	if json.Unmarshal(raw, &value) != nil || !wholeSecond.MatchString(value) {
		return time.Time{}, errors.New("expected RFC3339 whole seconds with a time zone")
	}
	t, err := time.Parse(time.RFC3339, value)
	return t.UTC(), err
}

// Decode structural constraints independently from submission time. Expired
// schedules must remain readable in progress, history and recovery snapshots.
func (s *Schedule) UnmarshalJSON(raw []byte) error {
	var input struct {
		NotBefore json.RawMessage
		Windows   json.RawMessage
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		return err
	}
	var windows []struct{ Start, End json.RawMessage }
	if input.Windows != nil {
		wd := json.NewDecoder(bytes.NewReader(input.Windows))
		wd.DisallowUnknownFields()
		if err := wd.Decode(&windows); err != nil {
			return err
		}
		if len(windows) == 0 {
			return errors.New("windows must be nonempty when supplied")
		}
	}
	if len(windows) > 32 || len(windows) == 0 && input.NotBefore == nil {
		return errors.New("provide a start time or up to 32 maintenance windows")
	}
	var out Schedule
	if input.NotBefore != nil {
		start, err := instant(input.NotBefore)
		if err != nil {
			return err
		}
		out.NotBefore = &start
	}
	for i, w := range windows {
		start, err := instant(w.Start)
		if err != nil {
			return err
		}
		end, err := instant(w.End)
		if err != nil {
			return err
		}
		if end.Sub(start) < time.Minute || i > 0 && start.Before(out.Windows[i-1].End) || out.NotBefore != nil && !end.After(*out.NotBefore) {
			return errors.New("windows must be ordered, disjoint, at least one minute long and end after notBefore")
		}
		out.Windows = append(out.Windows, Window{Start: start, End: end})
	}
	*s = out
	return nil
}

func gate(s *Schedule, now time.Time) string {
	if s == nil {
		return "open"
	}
	if s.NotBefore != nil && now.Before(*s.NotBefore) {
		return "scheduled"
	}
	if len(s.Windows) == 0 {
		return "open"
	}
	for _, w := range s.Windows {
		if now.Before(w.Start) {
			return "scheduled"
		}
		if now.Before(w.End) {
			return "open"
		}
	}
	return "expired"
}

func (s *Server) now() time.Time {
	if s.clock != nil {
		return s.clock().UTC()
	}
	return time.Now().UTC()
}

func (p *Progress) terminal() bool {
	return p == nil || p.Status == "complete" || p.Status == "rolled back" || p.Status == "cancelled" || p.Status == "expired"
}

func (p *Progress) hasNext() bool {
	return p.Index+1 < len(p.Stages)
}

func (d *Document) expire(id string) bool {
	d.Progress.Status = "expired"
	d.Progress.PendingIndex = nil
	d.Record("system", "schedule expired", id)
	return true
}
