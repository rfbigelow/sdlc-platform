package openspec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// These tests decode output recorded from OpenSpec 2.1.1. If a later
// release changes a shape the collector relies on, re-record the fixtures
// and the failure here shows what moved.

func load(t *testing.T, name string, v any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestDecodeList(t *testing.T) {
	var l List
	load(t, "list.json", &l)
	if l.NoRoot() || l.Root == nil || l.Root.Path == "" {
		t.Fatalf("root = %+v", l.Root)
	}
	if len(l.Changes) != 1 || l.Changes[0].Name != "first-reconciliation" || l.Changes[0].TotalTasks != 19 {
		t.Errorf("changes = %+v", l.Changes)
	}
}

func TestDecodeListNoRoot(t *testing.T) {
	var l List
	load(t, "list_no_root.json", &l)
	if !l.NoRoot() {
		t.Fatalf("NoRoot() = false for %+v", l)
	}
}

func TestDecodeShow(t *testing.T) {
	var s Show
	load(t, "show.json", &s)
	if s.ID != "first-reconciliation" || s.Title == "" || len(s.Deltas) != s.DeltaCount {
		t.Fatalf("show = id %q title %q deltas %d count %d", s.ID, s.Title, len(s.Deltas), s.DeltaCount)
	}
	if s.Deltas[0].Spec == "" || s.Deltas[0].Operation != "ADDED" {
		t.Errorf("delta = %+v", s.Deltas[0])
	}
}

func TestDecodeValidate(t *testing.T) {
	var bad, good Validation
	load(t, "validate_invalid.json", &bad)
	load(t, "validate_valid.json", &good)
	if it := bad.Items[0]; it.Valid || len(it.Issues) != 1 || it.Issues[0].Level != "WARNING" || it.Issues[0].Path == "" {
		t.Errorf("invalid = %+v", it)
	}
	if it := good.Items[0]; !it.Valid || len(it.Issues) != 0 {
		t.Errorf("valid = %+v", it)
	}
}

func TestDecodeStatus(t *testing.T) {
	var s Status
	load(t, "status.json", &s)
	if s.ChangeName != "first-reconciliation" || s.SchemaName != "spec-driven" || len(s.Artifacts) != 4 {
		t.Fatalf("status = %+v", s)
	}
	for _, a := range s.Artifacts {
		if a.ID == "" || a.Status != "done" {
			t.Errorf("artifact = %+v", a)
		}
	}
}
