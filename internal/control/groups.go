package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

var membershipName = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,47}$")

// RawMessage distinguishes an omitted field from an explicit null.
type membershipChange struct {
	Version    int64
	Devices    []string
	Department json.RawMessage
	Groups     json.RawMessage
}

func (d *Document) changeMembership(actor string, change membershipChange) error {
	if len(change.Devices) < 1 || len(change.Devices) > 500 {
		return errors.New("select between 1 and 500 distinct devices")
	}
	if change.Department == nil && change.Groups == nil {
		return errors.New("provide department or groups")
	}
	var department *string
	if change.Department != nil {
		if json.Unmarshal(change.Department, &department) != nil || department == nil || (*department != "" && !membershipName.MatchString(*department)) {
			return errors.New("invalid department, use a lowercase slug or an empty string")
		}
	}
	var groups []string
	if change.Groups != nil {
		if json.Unmarshal(change.Groups, &groups) != nil || groups == nil || len(groups) > 32 {
			return errors.New("provide an array of up to 32 groups")
		}
		slices.Sort(groups)
		for i, g := range groups {
			if !membershipName.MatchString(g) || (i > 0 && g == groups[i-1]) {
				return errors.New("group names must be distinct lowercase slugs")
			}
		}
	}
	seen := make(map[string]bool, len(change.Devices))
	for _, id := range change.Devices {
		dev := d.Fleet[id]
		if !deviceName.MatchString(id) || seen[id] || dev == nil || dev.Revoked {
			return fmt.Errorf("invalid, duplicate, unknown or revoked device %q", id)
		}
		seen[id] = true
	}
	for _, id := range change.Devices {
		dev := d.Fleet[id]
		changed := false
		if department != nil && dev.Department != *department {
			dev.Department = *department
			changed = true
		}
		if groups != nil && !slices.Equal(groups, dev.Groups) {
			dev.Groups = slices.Clone(groups)
			changed = true
		}
		if changed {
			d.Record(actor, "membership changed", id)
		}
	}
	return nil
}

type Selector struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func (s Selector) valid() bool {
	return (s.Kind == "group" || s.Kind == "department") && membershipName.MatchString(s.Name)
}

// Resolve only at preview or draft creation. Stored plans carry their own recipients.
func (d *Document) resolveSelector(target string, sel Selector) []string {
	ids := []string{}
	for id, dev := range d.Fleet {
		if dev == nil || dev.Revoked || dev.Target != target {
			continue
		}
		if sel.Kind == "department" && dev.Department == sel.Name || sel.Kind == "group" && slices.Contains(dev.Groups, sel.Name) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}
