package policy

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

var reservedName = regexp.MustCompile("^(con|prn|aux|nul|com[1-9]|lpt[1-9])$")

type hookCommand struct {
	Command string `json:"command"`
	Type    string `json:"type"`
}

type hookGroup struct {
	Hooks []hookCommand `json:"hooks"`
}

func entries(n *yaml.Node, section string, required []string, visit func(string, map[string]*yaml.Node) error, optional ...string) error {
	if n == nil {
		return nil
	}
	if n.Kind != yaml.SequenceNode || n.ShortTag() != "!!seq" || len(n.Content) == 0 {
		return diagnostic(n, section, "expected a nonempty list")
	}
	keys := append(required, optional...)
	for i, item := range n.Content {
		path := fmt.Sprintf("%s[%d]", section, i)
		fields, err := fields(item, path, keys...)
		if err != nil {
			return err
		}
		for _, key := range required {
			v := fields[key]
			if v == nil {
				return diagnostic(item, path+"."+key, "required field missing")
			}
			if !isString(v) || strings.TrimSpace(v.Value) == "" || strings.ContainsRune(v.Value, 0) || (key != "prompt" && strings.TrimSpace(v.Value) != v.Value) {
				return diagnostic(v, path+"."+key, "expected a nonblank string without NUL or surrounding whitespace (whitespace allowed for prompts)")
			}
		}
		if err := visit(path, fields); err != nil {
			return err
		}
	}
	return nil
}

func extensions(obj map[string]*yaml.Node, platforms []string, target string, permissions map[string][]string, seen map[string]bool, settings map[string]any, files map[string][]byte) error {
	err := entries(obj["guards"], "guards", []string{"deny"}, func(path string, f map[string]*yaml.Node) error {
		rule := f["deny"]
		if seen[rule.Value] {
			return diagnostic(rule, path+".deny", "duplicate or conflicting entry")
		}
		seen[rule.Value] = true
		if n := f["exceptTargets"]; n != nil {
			key := path + ".exceptTargets"
			excluded, err := list(n, key, make(map[string]bool))
			if err != nil {
				return err
			}
			for i, p := range excluded {
				if !slices.Contains(platforms, p) {
					return diagnostic(n.Content[i], key, "exception must name a declared target")
				}
			}
			if len(excluded) == len(platforms) {
				return diagnostic(n, key, "guard must apply to at least one target")
			}
			if slices.Contains(excluded, target) {
				return nil
			}
		}
		permissions["deny"] = append(permissions["deny"], rule.Value)
		return nil
	}, "exceptTargets")
	if err != nil {
		return err
	}

	hooks := make(map[string][]hookGroup)
	err = entries(obj["hooks"], "hooks", []string{"event", "command"}, func(path string, f map[string]*yaml.Node) error {
		event := f["event"].Value
		if event != "PreToolUse" && event != "PostToolUse" {
			return diagnostic(f["event"], path+".event", "unsupported hook event")
		}
		cmd := hookCommand{Type: "command", Command: f["command"].Value}
		hooks[event] = append(hooks[event], hookGroup{Hooks: []hookCommand{cmd}})
		return nil
	})
	if err != nil {
		return err
	}
	if len(hooks) > 0 {
		settings["hooks"] = hooks
	}

	plugins, known := obj["enabledPlugins"], obj["knownPlugins"]
	if known != nil && plugins == nil {
		return diagnostic(known, "knownPlugins", "requires enabledPlugins")
	}
	if plugins != nil {
		if known == nil {
			return diagnostic(plugins, "enabledPlugins", "requires knownPlugins")
		}
		names, err := list(known, "knownPlugins", make(map[string]bool))
		if err != nil {
			return err
		}
		for i, id := range names {
			name, market, _ := strings.Cut(id, "@")
			if !slug.MatchString(name) || !slug.MatchString(market) {
				return diagnostic(known.Content[i], "knownPlugins", "expected name@marketplace with two lowercase slugs")
			}
		}
		values, err := fields(plugins, "enabledPlugins", names...)
		if err != nil {
			return err
		}
		if len(values) == 0 {
			return diagnostic(plugins, "enabledPlugins", "expected at least one plugin")
		}
		enabled := make(map[string]bool)
		for name, node := range values {
			value := strings.ToLower(node.Value)
			if node.Kind != yaml.ScalarNode || node.ShortTag() != "!!bool" || (value != "true" && value != "false") {
				return diagnostic(node, "enabledPlugins."+name, "expected a boolean")
			}
			enabled[name] = value == "true"
		}
		settings["enabledPlugins"] = enabled
	}
	if agents := obj["agents"]; agents != nil && len(agents.Content) > 255 {
		return diagnostic(agents, "agents", "expected at most 255 agents")
	}
	return entries(obj["agents"], "agents", []string{"name", "description", "prompt"}, func(path string, f map[string]*yaml.Node) error {
		name := f["name"].Value
		if !slug.MatchString(name) || reservedName.MatchString(name) {
			return diagnostic(f["name"], path+".name", "expected a portable lowercase slug")
		}
		file := ".claude/agents/" + name + ".md"
		if _, ok := files[file]; ok {
			return diagnostic(f["name"], path+".name", "duplicate agent")
		}
		// Quoted JSON strings are valid YAML scalars and keep front matter isolated.
		description, err := json.Marshal(f["description"].Value)
		if err != nil {
			return err
		}
		files[file] = fmt.Appendf(nil, "---\nname: %q\ndescription: %s\n---\n%s\n", name, description, strings.TrimRight(f["prompt"].Value, "\n"))
		return nil
	})
}
