package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"cmc/internal/deployment"
	"cmc/internal/policy"
)

// Offline signing is a separate administrative path with its own key.
func packagePolicy(args []string, out, diag io.Writer) int {
	flags := flag.NewFlagSet("package", flag.ContinueOnError)
	flags.SetOutput(diag)
	target := flags.String("target", "", "target platform")
	workspace := flags.String("workspace", "", "isolated workspace")
	seq := flags.Int64("sequence", 0, "increasing revision number")
	keyFile := flags.String("key", "", "offline private key path")
	outFile := flags.String("out", "", "write the signed package to this file instead of standard output")
	if len(args) < 1 || flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *target == "" || strings.TrimSpace(*workspace) == "" || *seq < 1 || *keyFile == "" {
		fmt.Fprintln(diag, "usage: cmc package FILE --target OS --workspace NAME --sequence N --key PATH [--out FILE]")
		return 2
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintln(diag, err)
		return 1
	}
	files, err := policy.Files(data, *target)
	if err != nil {
		fmt.Fprintln(diag, err)
		return 2
	}
	raw, err := os.ReadFile(*keyFile)
	if err != nil {
		fmt.Fprintln(diag, "cannot read signing key")
		return 1
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		fmt.Fprintln(diag, "invalid key format")
		return 2
	}
	m := deployment.Manifest{Workspace: *workspace, Target: *target, Sequence: *seq, Files: files}
	canonical, err := json.Marshal(m)
	if err != nil {
		fmt.Fprintln(diag, err)
		return 1
	}
	digest := sha256.Sum256(canonical)
	m.ID = hex.EncodeToString(digest[:])
	signed, err := deployment.Sign(m, key)
	if err != nil {
		fmt.Fprintln(diag, err)
		return 1
	}
	if *outFile != "" {
		err = replaceFile(*outFile, signed)
	} else {
		_, err = out.Write(signed)
	}
	if err != nil {
		fmt.Fprintln(diag, err)
		return 1
	}
	return 0
}

// replaceFile writes beside path and renames, so a failed run leaves no partial
// file and keeps any earlier one. A symlink stays in place and its target is
// replaced.
func replaceFile(path string, data []byte) error {
	// Devices and pipes must not be renamed over.
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("--out must be a regular file; omit it to write to standard output")
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".cmc-package-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
