package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestEluxList checks web/elux.json, the settings eLux puts in the Chrome and
// Chromium managed folders itself: every policy must exist and every fixed value
// must fit. Names under "ignored" are ones eLux still writes but the browser no
// longer reads, so they must not be in the templates.
func TestEluxList(t *testing.T) {
	raw, err := webFS.ReadFile("web/elux.json")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Files []struct {
			File    string                     `json:"file"`
			Browser string                     `json:"browser"`
			When    string                     `json:"when"`
			Keys    map[string]json.RawMessage `json:"keys"`
			Details map[string]string          `json:"details"`
			Ignored map[string]string          `json:"ignored"`
		} `json:"files"`
		Cep     []string                     `json:"cep"`
		Related map[string]map[string]string `json:"related"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	tp, err := embeddedTemplates()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Policy{}
	for _, p := range tp.Policies {
		byName[p.Name] = p
	}
	if len(list.Files) == 0 {
		t.Fatal("no files")
	}
	for _, f := range list.Files {
		if !strings.HasSuffix(f.File, ".json") || f.When == "" || len(f.Keys) == 0 {
			t.Errorf("%s: needs a .json name, a when and keys", f.File)
		}
		if f.Browser != "chrome" && f.Browser != "chromium" {
			t.Errorf("%s: browser must be chrome or chromium, not %q", f.File, f.Browser)
		}
		for name, why := range f.Ignored {
			if _, ok := byName[name]; ok {
				t.Errorf("%s: %s is ignored, but it is in the policy templates", f.File, name)
			}
			if why == "" {
				t.Errorf("%s: ignored %s needs a reason", f.File, name)
			}
		}
		for name, v := range f.Keys {
			p, ok := byName[name]
			if !ok {
				t.Errorf("%s: %s is not in the policy templates", f.File, name)
				continue
			}
			if string(v) != "null" {
				if msg := checkTemplateValue(p, v); msg != "" {
					t.Errorf("%s: %s: %s", f.File, name, msg)
				}
			}
		}
		for name := range f.Details {
			if _, ok := f.Keys[name]; !ok {
				t.Errorf("%s: details for %s, which the file doesn't set", f.File, name)
			}
		}
	}
	for _, name := range list.Cep {
		if _, ok := byName[name]; !ok {
			t.Errorf("cep: %s is not in the policy templates", name)
		}
	}
	for browser, notes := range list.Related {
		if browser != "chrome" && browser != "chromium" {
			t.Errorf("related: unknown browser %q", browser)
		}
		for name := range notes {
			if _, ok := byName[name]; !ok {
				t.Errorf("related %s: %s is not in the policy templates", browser, name)
			}
		}
	}
}
