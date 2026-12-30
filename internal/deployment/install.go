package deployment

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

type Endpoint struct {
	Root, Workspace string
	Public          []byte
	// Previous holds retired public keys. They only authenticate the release
	// already recorded on disk; new releases must be signed with Public.
	Previous [][]byte
	rename   func(*os.Root, string, string) error
}

var (
	ErrDrift   = errors.New("managed files have changed")
	ErrRestore = errors.New("could not restore previous files")
	ErrBusy    = errors.New("another process holds the installation lock")
)

const stateName = ".cmc-state"
const lockName = ".cmc-lock"

// A nil snapshot means the file did not exist.
type snapshot struct {
	Content []byte
	Mode    os.FileMode
}
type state struct {
	Transaction string
	Bundle      []byte
	Originals   map[string]*snapshot
	Removed     bool
}

func read(root *os.Root, path string, max int64) (*snapshot, error) {
	info, err := root.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected regular file")
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("file too large")
	}
	return &snapshot{b, info.Mode().Perm()}, nil
}

var agentPaths = []string{".claude", ".claude/agents"}

// Claude Code reads managed files as an ordinary user, so other users need
// read access to files and read and search access to directories. Windows
// access is controlled by ACLs, not by these mode bits.
func hidden(info os.FileMode, need os.FileMode) bool {
	return runtime.GOOS != "windows" && info&need != need
}

func hiddenAgentDir(root *os.Root) (string, error) {
	for _, p := range agentPaths {
		info, err := root.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", err
		}
		if hidden(info.Mode(), 0005) {
			return p, nil
		}
	}
	return "", nil
}

// With create set, missing directories are added and existing ones are made
// accessible to other users.
func agentDirs(root *os.Root, create bool) error {
	for _, p := range agentPaths {
		info, err := root.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			if !create {
				return nil
			}
			if err = root.Mkdir(p, 0755); err != nil {
				return err
			}
			// Set the mode again because the umask applies to Mkdir.
			if runtime.GOOS != "windows" {
				if err = root.Chmod(p, 0755); err != nil {
					return err
				}
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("unsafe agent directory")
		}
		if create && hidden(info.Mode(), 0005) {
			keep := info.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
			if err = root.Chmod(p, keep|0055); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e Endpoint) Install(b []byte) error { _, err := e.Reconcile(b, nil); return err }
func (e Endpoint) Reconcile(b []byte, onDrift func(string) error) (map[string]string, error) {
	m, err := e.Authenticate(b)
	if err != nil {
		return nil, err
	}
	hashes := map[string]string{}
	if err = e.update(&m, b, install, onDrift, hashes); err != nil {
		return nil, err
	}
	return hashes, nil
}
func (e Endpoint) Uninstall() error { return e.update(nil, nil, uninstall, nil, nil) }
func (e Endpoint) Verify() error    { return e.update(nil, nil, verify, nil, nil) }

// Recover repairs a previously interrupted operation without contacting the server.
func (e Endpoint) Recover() error { return e.update(nil, nil, recoverOnly, nil, nil) }

type operation int

const (
	install operation = iota
	verify
	uninstall
	recoverOnly
)

func (e Endpoint) update(next *Manifest, bundle []byte, op operation, onDrift func(string) error, hashes map[string]string) error {
	root, err := os.OpenRoot(e.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Lstat(lockName); err == nil && !info.Mode().IsRegular() {
		return errors.New("unsafe lock file")
	}
	guard, err := root.OpenFile(lockName, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err = lock(guard); err != nil {
		return fmt.Errorf("acquire installation lock: %w", err)
	}
	if op == recoverOnly {
		if _, err = root.Lstat(journalName); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
	}
	stored, err := read(root, stateName, 4*MaxBundle)
	if err != nil {
		return err
	}
	st := state{Originals: map[string]*snapshot{}}
	var current Manifest
	if stored != nil {
		if json.Unmarshal(stored.Content, &st) != nil || st.Originals == nil {
			return errors.New("invalid installation state")
		}
		current, err = e.authenticateStored(st.Bundle)
		if err != nil {
			return err
		}
		if next != nil && (next.Sequence < current.Sequence || next.Sequence == current.Sequence &&
			(next.ID != current.ID || !maps.EqualFunc(next.Files, current.Files, bytes.Equal))) {
			return errors.New("stale or conflicting sequence")
		}
		if st.Removed {
			current.Files = nil
		}
		if len(current.Files) != len(st.Originals) {
			return errors.New("invalid ownership record")
		}
		for p := range current.Files {
			if _, ok := st.Originals[p]; !ok {
				return errors.New("missing backup")
			}
		}
	}
	if err = recoverPending(root, st.Transaction); err != nil {
		return errors.Join(ErrRestore, err)
	}
	if op == recoverOnly {
		return nil
	}
	remove := op == uninstall
	if next == nil && current.Files == nil {
		if remove {
			return nil
		}
		return errors.New("no installation")
	}
	if len(current.Files) > 1 || next != nil && len(next.Files) > 1 {
		if err = agentDirs(root, false); err != nil {
			return err
		}
	}
	before := map[string]*snapshot{}
	after := map[string]*snapshot{}
	// Changed content blocks removal. A path that other users cannot read is
	// drift that install repairs, but it does not put any local edit at risk.
	changed, unreadable := false, ""
	if len(current.Files) > 1 {
		if unreadable, err = hiddenAgentDir(root); err != nil {
			return err
		}
	}
	for p, expected := range current.Files {
		actual, err := read(root, p, MaxBundle)
		if err != nil {
			return err
		}
		before[p] = actual
		if actual == nil || !bytes.Equal(actual.Content, expected) {
			changed = true
		} else if hidden(actual.Mode, 0004) {
			unreadable = p
		}
		if next == nil || next.Files[p] == nil {
			after[p] = st.Originals[p]
			delete(st.Originals, p)
		}
	}
	if changed && next == nil {
		return ErrDrift
	}
	if unreadable != "" && op == verify {
		return fmt.Errorf("%w: other users cannot read %s", ErrDrift, unreadable)
	}
	drift := changed || unreadable != ""
	// A drift report counts as a rollout failure, so only changed content is
	// reported. Permissions are repaired without one.
	if changed && next != nil && onDrift != nil {
		if err = onDrift(current.ID); err != nil {
			return err
		}
	}
	if next == nil && !remove {
		return nil
	}
	if next != nil {
		if !drift && bytes.Equal(st.Bundle, bundle) && !st.Removed {
			for p, file := range before {
				hashes[p] = fmt.Sprintf("%x", sha256.Sum256(file.Content))
			}
			return nil
		}
		if len(next.Files) > 1 {
			if err = agentDirs(root, true); err != nil {
				return err
			}
		}
		for p, b := range next.Files {
			if _, owned := before[p]; !owned {
				original, err := read(root, p, MaxBundle)
				if err != nil {
					return err
				}
				before[p] = original
				st.Originals[p] = original
			}
			after[p] = &snapshot{b, 0644}
		}
		st.Bundle = bundle
	}
	st.Transaction = rand.Text()
	st.Removed = remove
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if len(data) > 4*MaxBundle {
		return errors.New("backups too large")
	}
	after[stateName] = &snapshot{data, 0600}
	return e.commit(root, journal{st.Transaction, before}, after, next, hashes)
}

func stage(root *os.Root, path string, s *snapshot) (string, error) {
	if s == nil {
		return "", nil
	}
	name := filepath.Join(filepath.Dir(path), ".cmc-"+rand.Text())
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(s.Content)
	if err == nil {
		err = f.Chmod(s.Mode.Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		root.Remove(name)
		return "", err
	}
	return name, nil
}

// Prepare forward and reverse writes before replacing any file. Commit the
// ownership record last so a failed apply never advances the release number.
func (e Endpoint) commit(root *os.Root, j journal, after map[string]*snapshot, next *Manifest, hashes map[string]string) error {
	before := j.Before
	paths := append(slices.Sorted(maps.Keys(before)), stateName)
	forward, reverse := map[string]string{}, map[string]string{}
	defer func() {
		for _, names := range []map[string]string{forward, reverse} {
			for _, name := range names {
				if name != "" {
					root.Remove(name)
				}
			}
		}
	}()
	for _, p := range paths {
		var err error
		forward[p], err = stage(root, p, after[p])
		if err != nil {
			return err
		}
		reverse[p], err = stage(root, p, before[p])
		if err != nil {
			return err
		}
	}
	if err := prepare(root, j); err != nil {
		return err
	}
	replace := func(name, p string) error {
		if name == "" {
			err := root.Remove(p)
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if e.rename != nil {
			return e.rename(root, name, p)
		}
		return root.Rename(name, p)
	}
	restore := func(count int, err error) error {
		for j := count - 1; j >= 0; j-- {
			p := paths[j]
			if failure := replace(reverse[p], p); failure != nil {
				err = errors.Join(err, ErrRestore, fmt.Errorf("restore %s from %q: %w", p, reverse[p], failure))
				delete(reverse, p) // Retain the recovery copy for the operator.
			}
		}
		if !errors.Is(err, ErrRestore) {
			if cleanup := root.Remove(journalName); cleanup != nil {
				return errors.Join(err, ErrRestore, cleanup)
			}
		}
		return err
	}
	for i, p := range paths {
		if err := replace(forward[p], p); err != nil {
			return restore(i, err)
		}
		if p == stateName {
			break
		}
		actual, err := read(root, p, MaxBundle)
		if err != nil {
			return restore(i+1, err)
		}
		expected := after[p]
		if (actual == nil) != (expected == nil) || actual != nil && !bytes.Equal(actual.Content, expected.Content) {
			return restore(i+1, errors.New("write verification failed"))
		}
		if next != nil && next.Files[p] != nil {
			hashes[p] = fmt.Sprintf("%x", sha256.Sum256(actual.Content))
		}
	}
	return root.Remove(journalName)
}
