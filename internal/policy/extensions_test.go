package policy

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

func TestExtensionSchema(t *testing.T) {
	schema, err := jsonschema.NewCompiler().Compile("../../schemas/policy.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		input string
		valid bool
	}{
		{"hooks: [{event: PostToolUse, command: 'exit 1'}]", true},
		{"hooks: [{event: PreToolUse, command: 'exit 2'}]", true},
		{"hooks: [{event: Other, command: x}]", false},
		{"hooks: [{event: PreToolUse, command: ' '}]", false},
		{"hooks: [{event: PreToolUse, command: x, async: true}]", false},
		{"hooks: []", false},
		{"knownPlugins: [commit-commands@claude-plugins-official]\nenabledPlugins: {commit-commands@claude-plugins-official: true}", true},
		{"knownPlugins: [commit-commands@claude-plugins-official]\nenabledPlugins: {commit-commands@claude-plugins-official: 'false'}", false},
		{"enabledPlugins: {unknown@claude-plugins-official: true}", false},
		{"knownPlugins: [bad]\nenabledPlugins: {bad: false}", false},
		{"knownPlugins: [test@market]\nenabledPlugins: {test@market: true}", true},
		{"agents: [{name: review, description: Review, prompt: Check}]", true},
		{"agents: [{name: ../x, description: Review, prompt: Check}]", false},
		{"agents: [{name: com1, description: Review, prompt: Check}]", false},
		{"agents: [{name: review, description: Review}]", false},
		{"agents: [{name: review, description: Review, prompt: Check, path: other}]", false},
		{"guards: [{deny: two}]", true},
		{"guards: [{deny: two, exceptTargets: [other]}]", false},
		{"guards: [{deny: two, exceptTargets: []}]", false},
		{"guards: [{deny: two, exceptTargets: [linux, linux]}]", false},
	} {
		data := []byte(fixture + tt.input)
		var obj any
		if err := yaml.Unmarshal(data, &obj); err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(obj); (err == nil) != tt.valid {
			t.Errorf("schema %q: %v", tt.input, err)
		}
		if out, err := Render(data, ""); (err == nil) != tt.valid || out != nil {
			t.Errorf("validation %q: %v", tt.input, err)
		}
	}
}

func TestExtensionConflicts(t *testing.T) {
	for _, extra := range []string{
		"knownPlugins: [test@market]\nenabledPlugins: {unknown@market: true}",
		"guards: [{deny: one}]",
		"guards: [{deny: two, exceptTargets: [linux]}]",
		"guards: [{deny: two, exceptTargets: [windows]}]",
		"guards: [{deny: two}, {deny: two}]",
		"agents: [{name: review, description: A, prompt: B}, {name: review, description: C, prompt: D}]",
		"knownPlugins: [commit-commands@claude-plugins-official]\nenabledPlugins: {commit-commands@claude-plugins-official: !!bool hidden}",
	} {
		if out, err := Render([]byte(fixture+extra), ""); err == nil || out != nil || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%s: %v", extra, err)
		}
	}
}

func TestManagedSettings(t *testing.T) {
	data := read(t, "../../examples/managed.yaml")
	want := read(t, "testdata/managed.golden")
	for _, target := range []string{"linux", "macos", "windows"} {
		expected := want
		if target == "windows" {
			expected = bytes.Replace(want, []byte(",\n      \"Read(./demo.txt)\""), nil, 1)
		}
		got, err := Render(data, target)
		if err != nil || !bytes.Equal(expected, got) {
			t.Errorf("%s: %s %v", target, got, err)
		}
	}
}

func TestManagedFiles(t *testing.T) {
	data := read(t, "../../examples/managed.yaml")
	schema, err := jsonschema.NewCompiler().Compile("../../schemas/policy.json")
	if err != nil {
		t.Fatal(err)
	}
	var obj any
	if err := yaml.Unmarshal(data, &obj); err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(obj); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"linux", "macos", "windows"} {
		files, err := Files(data, target)
		want, renderErr := Render(data, target)
		if err != nil || renderErr != nil || len(files) != 2 || !bytes.Equal(files["managed-settings.json"], want) || string(files[".claude/agents/review.md"]) != "---\nname: \"review\"\ndescription: \"Review changes\"\n---\nCheck the diff for defects.\n" {
			t.Errorf("%s: %q %v %v", target, files, err, renderErr)
		}
	}
	files, err := Files([]byte(fixture), "linux")
	if err != nil || len(files) != 1 {
		t.Errorf("plain files %v %v", files, err)
	}
}

func TestAgentLimits(t *testing.T) {
	var data strings.Builder
	data.WriteString(fixture + "agents:\n")
	for _, name := range []string{"true", "null", "123"} {
		fmt.Fprintf(&data, "  - {name: '%s', description: Test, prompt: Check}\n", name)
		files, err := Files([]byte(data.String()), "linux")
		if err != nil {
			t.Fatal(err)
		}
		var meta map[string]any
		if err := yaml.Unmarshal(files[".claude/agents/"+name+".md"], &meta); err != nil || meta["name"] != name {
			t.Fatalf("%v %v", meta, err)
		}
	}
	for i := 3; i < 255; i++ {
		fmt.Fprintf(&data, "  - {name: test%d, description: Test, prompt: Check}\n", i)
	}
	if files, err := Files([]byte(data.String()), "linux"); err != nil || len(files) != 256 {
		t.Fatalf("boundary %d %v", len(files), err)
	}
	data.WriteString("  - {name: extra, description: Test, prompt: Check}\n")
	if _, err := Render([]byte(data.String()), ""); err == nil {
		t.Error("accepted 256 agents")
	}
	schema, err := jsonschema.NewCompiler().Compile("../../schemas/policy.json")
	if err != nil {
		t.Fatal(err)
	}
	var obj any
	if err := yaml.Unmarshal([]byte(data.String()), &obj); err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(obj); err == nil {
		t.Error("schema accepted 256 agents")
	}
}
