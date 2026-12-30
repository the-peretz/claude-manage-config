package main

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"strings"
)

// protectDatabase keeps a SQLite database private to its owner, whatever the
// mode of its directory. It creates a missing file with mode 0600, which SQLite
// then copies to its journal files, and tightens files that already exist.
// PostgreSQL connection strings, file: URIs and in-memory databases are left
// alone.
func protectDatabase(dsn string) {
	for _, prefix := range []string{"postgres://", "postgresql://", "file:"} {
		if strings.HasPrefix(dsn, prefix) {
			return
		}
	}
	// As in the SQLite driver, options follow the first question mark.
	path := dsn
	if i := strings.IndexByte(path, '?'); i >= 1 {
		path = path[:i]
	}
	if path == ":memory:" {
		return
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		err = file.Close()
	}
	if err != nil && !errors.Is(err, fs.ErrExist) {
		log.Printf("warning: cannot create a private database file: %v", err)
		return
	}
	for _, name := range []string{path, path + "-journal", path + "-wal", path + "-shm"} {
		info, err := os.Stat(name)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0077 != 0 {
			err = os.Chmod(name, 0600)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("warning: the database may be readable by other users, cannot set mode 0600: %v", err)
		}
	}
}
