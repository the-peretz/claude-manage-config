package deployment

import (
	"encoding/json"
	"errors"
	"os"
)

const journalName = ".cmc-journal"

type journal struct {
	Transaction string
	Before      map[string]*snapshot
}

func prepare(root *os.Root, j journal) error {
	b, err := json.Marshal(j)
	if err != nil {
		return err
	}
	if len(b) > 4*MaxBundle {
		return errors.New("recovery data too large")
	}
	temp, err := stage(root, journalName, &snapshot{b, 0600})
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	return root.Rename(temp, journalName)
}

// The state rename commits a transaction. Interrupted recovery can itself
// restart because the journal retains every preimage until recovery finishes.
func recoverPending(root *os.Root, committed string) error {
	s, err := read(root, journalName, 4*MaxBundle)
	if err != nil || s == nil {
		return err
	}
	var j journal
	if json.Unmarshal(s.Content, &j) != nil || j.Transaction == "" || len(j.Before) == 0 {
		return errors.New("invalid recovery journal")
	}
	if j.Transaction != committed {
		for p := range j.Before {
			if !validPath(p) {
				return errors.New("invalid recovery path")
			}
		}
		if err = agentDirs(root, false); err != nil {
			return err
		}
		for p, old := range j.Before {
			if _, err = read(root, p, MaxBundle); err != nil {
				return err
			}
			if old == nil {
				if err = root.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				continue
			}
			name, err := stage(root, p, old)
			if err != nil {
				return err
			}
			if err = root.Rename(name, p); err != nil {
				root.Remove(name)
				return err
			}
		}
	}
	return root.Remove(journalName)
}
