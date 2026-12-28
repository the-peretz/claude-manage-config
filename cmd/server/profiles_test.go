package main

import (
	"os"
	"path/filepath"
	"testing"

	"cmc/internal/control"
)

func TestAlertProfiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	const fixture = `{"notificationLabel":"operations","notifications":{
 "ops":{"type":"slack","urlEnv":"CMC_TEST_SLACK"},
 "support":{"type":"teams","urlEnv":"CMC_TEST_TEAMS"},
 "events":{"type":"webhook","urlEnv":"CMC_TEST_EVENTS","tokenEnv":"CMC_TEST_TOKEN"}}}`
	if err := os.WriteFile(path, []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CMC_TEST_SLACK", "https://example.org/slack")
	t.Setenv("CMC_TEST_TEAMS", "https://example.org/teams")
	t.Setenv("CMC_TEST_EVENTS", "https://example.org/events")
	t.Setenv("CMC_TEST_TOKEN", "")
	api := new(control.Server)
	if loadProfiles(api, path) == nil {
		t.Fatal("missing referenced token accepted")
	}
	t.Setenv("CMC_TEST_TOKEN", "example-token")
	if err := loadProfiles(api, path); err != nil {
		t.Fatal(err)
	}
	if len(api.Destinations) != 3 || api.NotificationLabel != "operations" || api.Destinations["events"].Type() != "webhook" {
		t.Fatal("missing destinations")
	}
	binding := api.Destinations["events"].Binding()
	t.Setenv("CMC_TEST_TOKEN", "replacement")
	if err := loadProfiles(api, path); err != nil || api.Destinations["events"].Binding() != binding {
		t.Fatal("token rotation changed destination", err)
	}
	t.Setenv("CMC_TEST_EVENTS", "https://example.org/replacement")
	if err := loadProfiles(api, path); err != nil || api.Destinations["events"].Binding() == binding {
		t.Fatal("changed destination kept binding", err)
	}
}
