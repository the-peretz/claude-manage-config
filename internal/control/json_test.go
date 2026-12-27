package control

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStrictRequests(t *testing.T) {
	for _, doc := range []string{
		`{"rollout":{"stages":[{"automatic":true}],"stages":[{}]}}`,
		`{"rollout":{"stages":[{"devices":[],"Devices":[]}]}}`,
		`{"ID":"one","id":"two"}`,
		`{"id":"one","\u0069d":"two"}`,
		`{"id":"one"} {}`,
	} {
		var body struct {
			ID      string
			Rollout json.RawMessage
		}
		w := httptest.NewRecorder()
		if decode(w, httptest.NewRequest("POST", "/", strings.NewReader(doc)), &body) || w.Code != 400 {
			t.Errorf("accepted %s", doc)
		}
	}
}
func TestFrozenRollout(t *testing.T) {
	d := Document{Fleet: map[string]*Device{"a": {Target: "linux"}}}
	rev := Revision{Target: "linux", Rollout: []byte(`{"Stages":[{"devices":["a"],"windowSeconds":20,"minSuccess":100}]}`)}
	if err := d.freezeRollout(&rev); err != nil {
		t.Fatal(err)
	}
	if string(rev.Rollout) != `{"stages":[{"devices":["a"],"automatic":false,"windowSeconds":20,"minSuccess":100,"maxFailure":0}]}` {
		t.Fatal(string(rev.Rollout))
	}
}
