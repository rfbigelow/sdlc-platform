package envelope

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestStatusExitCodeAndShape(t *testing.T) {
	cases := []struct {
		env  Envelope
		code int
	}{
		{New("diff", map[string]int{"n": 1}), ExitOK},
		{Skip("checks", "no project config"), ExitOK},
		{Fail("openspec", "openspec: not found"), ExitError},
	}
	for _, c := range cases {
		if got := c.env.ExitCode(); got != c.code {
			t.Errorf("%s: exit code %d, want %d", c.env.Status, got, c.code)
		}
		var buf bytes.Buffer
		if err := Write(&buf, c.env); err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
			t.Fatalf("%s: output is not one JSON document: %v", c.env.Status, err)
		}
		for _, k := range []string{"collector", "schemaVersion", "status", "facts", "findings"} {
			if _, ok := m[k]; !ok {
				t.Errorf("%s: missing field %q", c.env.Status, k)
			}
		}
		if c.env.Status != OK && m["reason"] == nil {
			t.Errorf("%s: missing reason", c.env.Status)
		}
		if c.env.Status != OK && m["facts"] != nil {
			t.Errorf("%s: facts should be null, got %v", c.env.Status, m["facts"])
		}
	}
}
