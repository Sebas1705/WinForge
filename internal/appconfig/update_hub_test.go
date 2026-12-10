package appconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateHubPreservesOtherFieldsAndSurvivesAStaleProfileSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"profilesDir":"old","extra":[1],"hub":{"future":true,"theme":"dark"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &Store{Path: path}
	stale, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateHub(func(h *HubSettings) { h.Language = "es" }); err != nil {
		t.Fatal(err)
	}
	stale.ProfilesDir = "new"
	if err := store.Save(stale); err != nil {
		t.Fatal(err)
	}
	fields, cfg, err := store.read()
	if err != nil || cfg.ProfilesDir != "new" || cfg.Hub.Language != "es" || cfg.Hub.Theme != "dark" {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	var extra []int
	var hubFields map[string]json.RawMessage
	if json.Unmarshal(fields["extra"], &extra) != nil || len(extra) != 1 || extra[0] != 1 ||
		json.Unmarshal(fields["hub"], &hubFields) != nil || string(hubFields["future"]) != "true" {
		t.Fatalf("unexpected fields: %v", fields)
	}
}
