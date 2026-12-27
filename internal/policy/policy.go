// Package policy validates local v1 documents and renders portable settings.
package policy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	slug       = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
	syntaxLine = regexp.MustCompile("^yaml: line ([0-9]+):")
)

func diagnostic(n *yaml.Node, path, reason string) error {
	return fmt.Errorf("%d:%d %s: %s", n.Line, n.Column, path, reason)
}

func isString(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str" }

// Read nodes directly so aliases, duplicate keys and non-string scalars cannot
// disappear through expansion or type conversion.
func fields(n *yaml.Node, path string, allowed ...string) (map[string]*yaml.Node, error) {
	if n.Kind != yaml.MappingNode || n.ShortTag() != "!!map" {
		return nil, diagnostic(n, path, "expected a mapping")
	}
	result := make(map[string]*yaml.Node)
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		if !isString(key) || !slices.Contains(allowed, key.Value) {
			return nil, diagnostic(key, path, "unknown field")
		}
		if result[key.Value] != nil {
			return nil, diagnostic(key, path+"."+key.Value, "duplicate field")
		}
		result[key.Value] = n.Content[i+1]
	}
	return result, nil
}

func list(n *yaml.Node, path string, seen map[string]bool) ([]string, error) {
	if n.Kind != yaml.SequenceNode || n.ShortTag() != "!!seq" || len(n.Content) == 0 {
		return nil, diagnostic(n, path, "expected a nonempty list")
	}
	values := make([]string, 0, len(n.Content))
	for i, item := range n.Content {
		field := fmt.Sprintf("%s[%d]", path, i)
		value := item.Value
		if !isString(item) || value == "" || strings.TrimSpace(value) != value {
			return nil, diagnostic(item, field, "expected a nonblank string without surrounding whitespace")
		}
		if seen[value] {
			return nil, diagnostic(item, field, "duplicate or conflicting entry")
		}
		seen[value] = true
		values = append(values, value)
	}
	return values, nil
}

func document(data []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc, extra yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if match := syntaxLine.FindStringSubmatch(err.Error()); match != nil {
			return nil, fmt.Errorf("line %s $: malformed YAML", match[1])
		}
		return nil, fmt.Errorf("$: expected one valid YAML document")
	}
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, diagnostic(&extra, "$", "unexpected second document")
		}
		if match := syntaxLine.FindStringSubmatch(err.Error()); match != nil {
			return nil, fmt.Errorf("line %s $: invalid trailing YAML", match[1])
		}
		return nil, fmt.Errorf("$: invalid trailing YAML")
	}
	return doc.Content[0], nil
}

// Render checks one YAML document. An empty target validates without output.
func Render(data []byte, target string) ([]byte, error) {
	files, err := Files(data, target)
	return files["managed-settings.json"], err
}

// Files returns the complete deployment payload. An empty target validates only.
func Files(data []byte, target string) (map[string][]byte, error) {
	root, err := document(data)
	if err != nil {
		return nil, err
	}
	required := []string{"apiVersion", "name", "targets", "permissions"}
	obj, err := fields(root, "$", append(required, "guards", "hooks", "agents", "enabledPlugins", "knownPlugins")...)
	if err != nil {
		return nil, err
	}
	for _, key := range required {
		if obj[key] == nil {
			return nil, diagnostic(root, key, "required field missing")
		}
	}
	if v := obj["apiVersion"]; !isString(v) || v.Value != "v1" {
		return nil, diagnostic(v, "apiVersion", "expected v1")
	}
	if name := obj["name"]; !isString(name) || !slug.MatchString(name.Value) {
		return nil, diagnostic(name, "name", "expected a lowercase slug of 1–63 characters")
	}
	targets := obj["targets"]
	platforms, err := list(targets, "targets", make(map[string]bool))
	if err != nil {
		return nil, err
	}
	for i, v := range platforms {
		switch v {
		case "macos", "linux", "windows":
		default:
			return nil, diagnostic(targets.Content[i], fmt.Sprintf("targets[%d]", i), "unsupported platform")
		}
	}
	if target != "" && !slices.Contains(platforms, target) {
		return nil, diagnostic(targets, "targets", "requested target is not included")
	}
	permissions := obj["permissions"]
	kinds := []string{"allow", "ask", "deny"}
	rules, err := fields(permissions, "permissions", kinds...)
	if err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return nil, diagnostic(permissions, "permissions", "at least one rule is required")
	}
	seen := make(map[string]bool)
	output := make(map[string][]string)
	for _, kind := range kinds {
		if n := rules[kind]; n != nil {
			output[kind], err = list(n, "permissions."+kind, seen)
			if err != nil {
				return nil, err
			}
		}
	}
	settings := map[string]any{"permissions": output}
	files := make(map[string][]byte)
	if err := extensions(obj, platforms, target, output, seen, settings, files); err != nil {
		return nil, err
	}
	if target == "" {
		return nil, nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(settings); err != nil {
		return nil, err
	}
	files["managed-settings.json"] = buf.Bytes()
	return files, nil
}
