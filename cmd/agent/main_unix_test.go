//go:build darwin || linux

package main

import (
	"os"
	"testing"
)

func TestRootWarning(t *testing.T) {
	root := t.TempDir()
	for mode, warns := range map[os.FileMode]bool{0700: true, 0750: true, 0711: false, 0755: false} {
		if err := os.Chmod(root, mode); err != nil {
			t.Fatal(err)
		}
		if (rootWarning(root) != "") != warns {
			t.Fatalf("mode %o", mode)
		}
		if info, err := os.Stat(root); err != nil || info.Mode().Perm() != mode {
			t.Fatalf("changed the root: %v", err)
		}
	}
}
