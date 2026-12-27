package policy

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

const fixture = "apiVersion: v1\nname: a\ntargets: [linux]\npermissions: {allow: [one]}\n"

func TestSchemaAgreement(t *testing.T) {
	c := jsonschema.NewCompiler()
	schema, err := c.Compile("../../schemas/policy.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		from, to string
		valid    bool
	}{
		{"name: a", "name: a", true},
		{"name: a", "name: " + strings.Repeat("a", 63), true},
		{"name: a", "name: team-9", true},
		{"name: a", "name: " + strings.Repeat("a", 64), false},
		{"name: a", "name: -a", false},
		{"name: a", "name: A", false},
		{"name: a", "name: a-", false},
		{"name: a", "name: 1", false},
		{"name: a", "", false},
		{"name: a", "name: a\nextra: hidden", false},
		{"v1", "v2", false},
		{"linux", "", false},
		{"linux", "linux, linux", false},
		{"linux", "bsd", false},
		{"allow: [one]", "", false},
		{"allow", "other", false},
		{"[one]", "null", false},
		{"[one]", "one", false},
		{"one", "true", false},
		{"one", "", false},
		{"one", "one, one", false},
		{"one", "' '", false},
		{"one", "' one'", false},
		{"one", "'one '", false},
		{"one", "'one two'", true},
	} {
		input := []byte(strings.Replace(fixture, tt.from, tt.to, 1))
		var obj any
		if err := yaml.Unmarshal(input, &obj); err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(obj); (err == nil) != tt.valid {
			t.Errorf("schema: %q error %v", input, err)
		}
		if out, err := Render(input, ""); (err == nil) != tt.valid || out != nil {
			t.Errorf("validation: %q error %v output %q", input, err, out)
		}
	}
}

func TestStrictYAML(t *testing.T) {
	for _, input := range []string{"", "null", "---", "[hidden", fixture + "---\n", fixture + "name: hidden", fixture + "hidden: 1", strings.Replace(fixture, "one", "&ref hidden, *ref", 1), strings.Replace(fixture, "one", "!custom hidden", 1), strings.Replace(fixture, "allow: [one]", "allow: [one], allow: [hidden]", 1), strings.Replace(fixture, "allow: [one]", "allow: [hidden], deny: [hidden]", 1)} {
		if out, err := Render([]byte(input), "linux"); err == nil || out != nil || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%q: %q %v", input, out, err)
		}
	}
	input := strings.Replace(fixture, "one", "one, null", 1)
	if _, err := Render([]byte(input), "linux"); err == nil || !strings.Contains(err.Error(), "permissions.allow[1]") || !strings.Contains(err.Error(), "4:") {
		t.Errorf("missing path or line: %v", err)
	}
	if _, err := Render([]byte(fixture), "windows"); err == nil {
		t.Error("excluded target")
	}
}

func TestRender(t *testing.T) {
	want := read(t, "testdata/settings.golden")
	for _, input := range [][]byte{read(t, "../../examples/policy.yaml"), []byte("permissions: {deny: ['Read(./.env)'], ask: ['Bash(*)']}\ntargets: [linux, windows, macos]\nname: engineering\napiVersion: v1")} {
		for _, target := range []string{"linux", "windows", "macos", "linux"} {
			got, err := Render(input, target)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("%s %q %v", target, got, err)
			}
		}
	}
	got, err := Render([]byte(strings.Replace(fixture, "one", "ζ, a", 1)), "linux")
	if err != nil || !strings.Contains(string(got), "\"ζ\",\n      \"a\"") {
		t.Errorf("rule order: %q %v", got, err)
	}
}
