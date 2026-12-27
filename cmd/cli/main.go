package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"cmc/internal/policy"
	"github.com/pmezard/go-difflib/difflib"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, diag io.Writer) int {
	var paths []string
	var target string
	switch {
	case len(args) == 2 && args[0] == "validate":
		paths = args[1:]
	case (len(args) == 4 && (args[0] == "render" || args[0] == "submit") || len(args) == 5 && args[0] == "diff") && args[len(args)-2] == "--target" && args[len(args)-1] != "":
		paths = args[1 : len(args)-2]
		target = args[len(args)-1]
	default:
		fmt.Fprintln(diag, "usage: cmc validate FILE | cmc submit FILE --target OS | cmc render FILE --target OS | cmc diff OLD NEW --target OS")
		return 2
	}
	var results [][]byte
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(diag, err)
			return 1
		}
		rendered, err := policy.Render(data, target)
		if err != nil {
			fmt.Fprintf(diag, "%s: %v\n", path, err)
			return 2
		}
		if args[0] == "submit" {
			if err := submit(data, target); err != nil {
				fmt.Fprintln(diag, err)
				return 1
			}
			fmt.Fprintln(out, "Draft submitted for review.")
			return 0
		}
		results = append(results, rendered)
	}
	result := results[0]
	if len(results) == 2 {
		diff, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
			A:        lines(results[0]),
			B:        lines(results[1]),
			FromFile: "old", ToFile: "new", Context: 3,
		})
		if err != nil {
			fmt.Fprintln(diag, err)
			return 1
		}
		result = []byte(diff)
	}
	if len(result) > 0 {
		if _, err := out.Write(result); err != nil {
			fmt.Fprintln(diag, err)
			return 1
		}
	}
	return 0
}

// Render always terminates the last line. SplitAfter also returns an empty suffix.
func lines(rendered []byte) []string {
	parts := strings.SplitAfter(string(rendered), "\n")
	return parts[:len(parts)-1]
}
