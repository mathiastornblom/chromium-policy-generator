package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// checkTemplateValue reports why v does not fit policy p, or "".
func checkTemplateValue(p Policy, raw json.RawMessage) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return err.Error()
	}
	switch p.Type {
	case "boolean":
		if _, ok := v.(bool); !ok {
			return "want true or false"
		}
	case "integer":
		n, ok := v.(json.Number)
		if _, err := n.Int64(); !ok || err != nil {
			return "want a whole number"
		}
	case "string":
		if _, ok := v.(string); !ok {
			return "want text"
		}
	case "list":
		l, ok := v.([]any)
		if !ok {
			return "want a list"
		}
		for _, x := range l {
			if _, ok := x.(string); !ok {
				return "want a list of strings"
			}
		}
	default:
		if _, ok := v.(map[string]any); !ok {
			return "want a JSON object"
		}
	}
	if len(p.Enum) > 0 && p.Type != "list" {
		got := fmt.Sprint(v)
		for _, e := range p.Enum {
			if fmt.Sprint(e.Value) == got {
				return ""
			}
		}
		return fmt.Sprintf("%s is not one of the options", got)
	}
	return ""
}

// TestEmbeddedCommunityTemplates checks the built-in starter templates against
// the built-in policy list, so a template never loads with skipped settings.
func TestEmbeddedCommunityTemplates(t *testing.T) {
	list, err := parseCommunity(embeddedCommunity)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) < 5 {
		t.Fatalf("only %d templates", len(list))
	}
	tp, err := embeddedTemplates()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Policy{}
	for _, p := range tp.Policies {
		byName[p.Name] = p
	}
	for _, tm := range list {
		chromeOnlyTemplate := slices.Equal(tm.Browsers, []string{"chrome"})
		for _, b := range tm.Browsers {
			if b != "chromium" && b != "chrome" {
				t.Errorf("%s: unknown browser %q", tm.ID, b)
			}
		}
		all := map[string]json.RawMessage{}
		for level, set := range map[string]map[string]json.RawMessage{"mandatory": tm.Policies, "recommended": tm.Recommended} {
			for name, raw := range set {
				all[name] = raw
				p, ok := byName[name]
				if !ok {
					t.Errorf("%s: %s is not in the policy templates", tm.ID, name)
					continue
				}
				if msg := checkTemplateValue(p, raw); msg != "" {
					t.Errorf("%s: %s = %s: %s", tm.ID, name, raw, msg)
				}
				onLinux := false
				for _, s := range p.Supported {
					if s.Platform == "linux" && s.Until == 0 {
						onLinux = true
					}
				}
				if !onLinux {
					t.Errorf("%s: %s is not supported on Linux", tm.ID, name)
				}
				if p.Deprecated {
					t.Errorf("%s: %s is deprecated", tm.ID, name)
				}
				if p.ChromeOnly && !chromeOnlyTemplate {
					t.Errorf("%s: %s only works in Google Chrome; set browsers to [\"chrome\"]", tm.ID, name)
				}
				if level == "recommended" && !p.Recommendable {
					t.Errorf("%s: %s can't be recommended", tm.ID, name)
				}
				if level == "mandatory" && !p.Mandatory {
					t.Errorf("%s: %s can only be recommended", tm.ID, name)
				}
			}
		}
		// No setting may be switched off by another setting of the same template.
		for name := range all {
			for _, l := range byName[name].Locks {
				raw, ok := all[l.By]
				if !ok {
					continue
				}
				var v any
				json.Unmarshal(raw, &v)
				if l.When == "set" || fmt.Sprint(v) == fmt.Sprint(l.Value) {
					t.Errorf("%s: %s has no effect because of %s", tm.ID, name, l.By)
				}
			}
		}
		for _, r := range tm.Review {
			if _, ok := all[r]; !ok {
				t.Errorf("%s: review names %s, which the template does not set", tm.ID, r)
			}
		}
	}
}

func TestParseCommunity(t *testing.T) {
	if _, err := parseCommunity([]byte(`{"schema":2,"templates":[]}`)); err == nil {
		t.Error("unknown schema accepted")
	}
	if _, err := parseCommunity([]byte(`not json`)); err == nil {
		t.Error("bad JSON accepted")
	}
	list, err := parseCommunity([]byte(`{"schema":1,"templates":[
		{"id":"a","name":"A","description":"","policies":{"X":true}},
		{"id":"a","name":"Duplicate","policies":{"X":true}},
		{"id":"","name":"No id","policies":{"X":true}},
		{"id":"empty","name":"No settings"},
		{"id":"b","name":"B","recommended":{"Y":1}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "a" || list[1].ID != "b" {
		t.Errorf("got %+v", list)
	}
}

func TestCommunityFetchAndFallback(t *testing.T) {
	old := communityURL
	defer func() { communityURL = old }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"schema":1,"templates":[{"id":"live","name":"Live","description":"x","policies":{"ShowHomeButton":true}}]}`))
	}))
	defer srv.Close()

	communityURL = srv.URL + "/index.json"
	res, err := (&communityCache{}).get(false, false)
	if err != nil || res.Source != "live" || len(res.Templates) != 1 || res.Templates[0].ID != "live" {
		t.Fatalf("live: %+v %v", res, err)
	}

	communityURL = srv.URL + "/missing"
	res, err = (&communityCache{}).get(false, false)
	if err != nil || res.Source != "embedded" || res.Reason == "" || len(res.Templates) < 5 {
		t.Fatalf("fallback: %+v %v", res, err)
	}

	res, err = (&communityCache{}).get(true, false)
	if err != nil || res.Source != "embedded" || res.Reason != "" {
		t.Fatalf("offline: %+v %v", res, err)
	}
}
