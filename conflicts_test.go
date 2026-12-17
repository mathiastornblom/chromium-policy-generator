package main

import "testing"

func TestLocksFromTemplates(t *testing.T) {
	tp, err := embeddedTemplates()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Policy{}
	for _, p := range tp.Policies {
		byName[p.Name] = p
	}
	want := []struct {
		target, by, when string
		value            any
	}{
		{"DefaultDownloadDirectory", "DownloadDirectory", "set", nil},
		{"JavascriptEnabled", "DefaultJavaScriptSetting", "set", nil},
		{"ProxyMode", "ProxySettings", "set", nil},
		{"AutoplayAllowlist", "AutoplayAllowed", "equals", true},
		{"FeedbackSurveysEnabled", "MetricsReportingEnabled", "equals", false},
		{"AccessCodeCastDeviceDuration", "AccessCodeCastEnabled", "equals", false},
		{"HomepageLocation", "HomepageIsNewTabPage", "equals", true},
		{"SSLErrorOverrideAllowedForOrigins", "SSLErrorOverrideAllowed", "equals", true},
		{"EnterpriseCustomLabel", "EnterpriseProfileBadgeToolbarSettings", "equals", 1},
		{"SystemTimezoneAutomaticDetection", "SystemTimezone", "set", nil},
	}
	for _, w := range want {
		p, ok := byName[w.target]
		if !ok {
			t.Errorf("%s missing", w.target)
			continue
		}
		found := false
		for _, l := range p.Locks {
			if l.By == w.by && l.When == w.when && l.Value == w.value && l.Reason != "" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no lock by %s %s %v; have %+v", w.target, w.by, w.when, w.value, p.Locks)
		}
	}
	// Partial conditions must not lock a whole policy.
	for _, name := range []string{"BasicAuthOverHttpEnabled", "URLBlocklist", "IdleTimeout", "IdleTimeoutActions"} {
		if l := byName[name].Locks; len(l) > 0 {
			t.Errorf("%s should not be locked: %+v", name, l)
		}
	}
	// No pair of policies may lock each other.
	for _, p := range tp.Policies {
		for _, l := range p.Locks {
			if q := byName[l.By]; q.lockedBy(p.Name) {
				t.Errorf("%s and %s lock each other", p.Name, l.By)
			}
		}
	}
}
