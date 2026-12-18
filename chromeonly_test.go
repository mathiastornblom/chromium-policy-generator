package main

import (
	"encoding/json"
	"sort"
	"testing"
)

func TestChromeOnlyRuleMatching(t *testing.T) {
	list := []Policy{
		{Name: "GeminiSettings", Category: "Miscellaneous"},
		{Name: "VoiceTypingSettings", Category: "Generative AI"},
		{Name: "RemoteAccessHostDomain", Category: "Remote access"},
		{Name: "SyncDisabled", Category: "Miscellaneous"},
		{Name: "SyncDisabledLater", Category: "Miscellaneous"}, // exact names do not match as prefixes
		{Name: "HomepageLocation", Category: "Startup, Home page and New Tab page"},
		{Name: "CloudManagementEnrollmentToken", Category: "Miscellaneous"},
	}
	markChromeOnly(list)
	want := map[string]bool{
		"GeminiSettings": true, "VoiceTypingSettings": true, "RemoteAccessHostDomain": true,
		"SyncDisabled": true, "SyncDisabledLater": false, "HomepageLocation": false,
		"CloudManagementEnrollmentToken": true,
	}
	for _, p := range list {
		if p.ChromeOnly != want[p.Name] {
			t.Errorf("%s: ChromeOnly = %v, want %v", p.Name, p.ChromeOnly, want[p.Name])
		}
		if p.ChromeOnly && p.ChromeOnlyReason == "" {
			t.Errorf("%s: no reason", p.Name)
		}
	}
}

// Every rule must still match a policy in the embedded templates, so names
// Google renames or removes are noticed and dropped from the list.
func TestChromeOnlyRulesMatchTemplates(t *testing.T) {
	tp, err := embeddedTemplates()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range chromeOnlyRules {
		found := false
		for i := range tp.Policies {
			if r.matches(&tp.Policies[i]) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("rule %+v matches no policy in the embedded templates", r)
		}
	}

	var linux []string
	byName := map[string]Policy{}
	for _, p := range tp.Policies {
		byName[p.Name] = p
		if p.ChromeOnly && current(p, "linux") {
			linux = append(linux, p.Name)
		}
	}
	sort.Strings(linux)
	t.Logf("%d Chrome-only policies on Linux: %v", len(linux), linux)
	if len(linux) < 30 {
		t.Errorf("only %d Chrome-only Linux policies; the rules may no longer match", len(linux))
	}
	for _, name := range []string{"GeminiActOnWebSettings", "RemoteAccessHostFirewallTraversal", "BrowserSignin", "CloudManagementEnrollmentToken", "HelpMeWriteSettings"} {
		if !byName[name].ChromeOnly {
			t.Errorf("%s should be Chrome-only", name)
		}
	}
	for _, name := range []string{"HomepageLocation", "ExtensionInstallForcelist", "PasswordManagerEnabled", "DefaultSearchProviderEnabled"} {
		if byName[name].ChromeOnly {
			t.Errorf("%s should not be Chrome-only", name)
		}
	}
}

func current(p Policy, platform string) bool {
	for _, s := range p.Supported {
		if s.Platform == platform && s.Until == 0 {
			return true
		}
	}
	return false
}

// The page hides Chrome-only policies in Chromium mode and leaves them out of
// the Chromium file, using the chromeOnly flag of /api/templates. Check that the
// flag reaches the JSON for tagged policies and is absent for the others.
func TestChromeOnlyInTemplatesJSON(t *testing.T) {
	tp, err := embeddedTemplates()
	if err != nil {
		t.Fatal(err)
	}
	b, err := jsonMarshal(tp)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Policies []map[string]any `json:"policies"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	flags := map[string]any{}
	for _, p := range out.Policies {
		flags[p["name"].(string)] = p["chromeOnly"]
	}
	if flags["GeminiActOnWebSettings"] != true || flags["SyncDisabled"] != true {
		t.Errorf("Chrome-only policies not flagged in JSON: %v %v", flags["GeminiActOnWebSettings"], flags["SyncDisabled"])
	}
	if v, ok := flags["HomepageLocation"]; !ok || v != nil {
		t.Errorf("HomepageLocation: chromeOnly = %v (present %v), want absent", v, ok)
	}
}
