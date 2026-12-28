package control

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"time"
)

const evidenceFreshness = 15 * time.Minute

type complianceFilters struct {
	Platform   string `json:"platform,omitempty"`
	Department string `json:"department,omitempty"`
	Group      string `json:"group,omitempty"`
	Revision   string `json:"revision,omitempty"`
}

type complianceRow struct {
	ID         string    `json:"id"`
	Platform   string    `json:"platform"`
	Department string    `json:"department,omitempty"`
	Groups     []string  `json:"groups,omitempty"`
	Assigned   string    `json:"assigned,omitempty"`
	Observed   string    `json:"observed,omitempty"`
	At         time.Time `json:"at,omitzero"`
	Status     string    `json:"status"`
}

type complianceSnapshot struct {
	Workspace        string            `json:"workspace"`
	AsOf             time.Time         `json:"asOf"`
	Version          int64             `json:"version"`
	Filters          complianceFilters `json:"filters"`
	FreshnessSeconds int               `json:"freshnessSeconds"`
	Verified         int               `json:"verified"`
	Assigned         int               `json:"assigned"`
	Counts           map[string]int    `json:"counts"`
	Rows             []complianceRow   `json:"rows"`
}

func evidence(d Device, now time.Time) string {
	switch {
	case d.Revoked:
		return "revoked"
	case d.Assigned == "":
		return "unassigned"
	case d.Status == "unknown" || d.At.IsZero() || d.At.After(now):
		return "pending"
	case now.Sub(d.At) > evidenceFreshness:
		return "stale"
	case d.Status == "drift", d.Status == "failed", d.Status == "restore_failed":
		return d.Status
	case d.Status == "verified" && d.Observed == d.Assigned:
		return "verified"
	default:
		return "pending"
	}
}

func (d *Document) complianceFilters(raw string) (complianceFilters, *Revision, bool) {
	var f complianceFilters
	var rev *Revision
	q, err := url.ParseQuery(raw)
	if err != nil {
		return f, nil, false
	}
	for key, values := range q {
		if len(values) != 1 || values[0] == "" {
			return f, nil, false
		}
		value := values[0]
		switch key {
		case "platform":
			if !slices.Contains([]string{"linux", "macos", "windows"}, value) {
				return f, nil, false
			}
			f.Platform = value
		case "department":
			if !membershipName.MatchString(value) {
				return f, nil, false
			}
			f.Department = value
		case "group":
			if !membershipName.MatchString(value) {
				return f, nil, false
			}
			f.Group = value
		case "revision":
			rev = d.revision(value)
			if rev == nil || rev.Status != "approved" {
				return f, nil, false
			}
			f.Revision = value
		default:
			return f, nil, false
		}
	}
	return f, rev, true
}

func (s *Server) compliance(w http.ResponseWriter, r *http.Request, d *Document) {
	f, rev, ok := d.complianceFilters(r.URL.RawQuery)
	if !ok {
		reject(w, 400, "invalid compliance filters")
		return
	}
	snapshot, err := d.snapshot(f, rev, s.now())
	if err != nil {
		reject(w, 500, "cannot read reviewed cohort")
		return
	}
	respond(w, 200, snapshot)
}

func (d *Document) snapshot(f complianceFilters, rev *Revision, now time.Time) (complianceSnapshot, error) {
	result := complianceSnapshot{
		Workspace: d.Workspace, AsOf: now, Version: d.Version, Filters: f,
		FreshnessSeconds: int(evidenceFreshness / time.Second),
		Counts:           map[string]int{"verified": 0, "pending": 0, "stale": 0, "failed": 0, "restore_failed": 0, "drift": 0, "unassigned": 0, "revoked": 0, "superseded": 0, "missing": 0},
		Rows:             []complianceRow{},
	}
	devices := d.Fleet
	var platform string
	if rev != nil {
		// Never re-resolve selectors or require frozen recipients to remain eligible.
		devices = map[string]*Device{}
		platform = rev.Target
		if len(rev.Rollout) > 0 {
			plan, err := decodePlan(rev.Rollout)
			if err != nil {
				return result, err
			}
			for _, stage := range plan.Stages {
				for _, id := range stage.Devices {
					devices[id] = d.Fleet[id]
				}
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(devices)) {
		dev := devices[id]
		// A missing record has a reviewed platform but no known current membership.
		row := complianceRow{ID: id, Platform: platform, Status: "missing"}
		if dev != nil {
			row.Platform = dev.Target
			row.Department = dev.Department
			row.Groups = dev.Groups
			row.Assigned = dev.Assigned
			row.Status = evidence(*dev, now)
			if dev.Status != "unknown" {
				row.Observed = dev.Observed
				row.At = dev.At.UTC()
			}
			if rev != nil && !dev.Revoked && dev.Assigned != "" && dev.Assigned != rev.ID {
				row.Status = "superseded"
			}
		}
		if f.Platform != "" && f.Platform != row.Platform ||
			f.Department != "" && f.Department != row.Department ||
			f.Group != "" && !slices.Contains(row.Groups, f.Group) {
			continue
		}
		result.Rows = append(result.Rows, row)
		result.Counts[row.Status]++
		if row.Assigned != "" && row.Status != "revoked" && row.Status != "superseded" {
			result.Assigned++
		}
	}
	result.Verified = result.Counts["verified"]
	return result, nil
}
