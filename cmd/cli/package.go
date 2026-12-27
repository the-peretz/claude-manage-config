package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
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
	if len(args) < 1 || flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *target == "" || strings.TrimSpace(*workspace) == "" || *seq < 1 || *keyFile == "" {
		fmt.Fprintln(diag, "usage: cmc package FILE --target OS --workspace NAME --sequence N --key PATH")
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
	if _, err = out.Write(signed); err != nil {
		fmt.Fprintln(diag, err)
		return 1
	}
	return 0
}
