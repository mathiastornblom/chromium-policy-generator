package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEmbeddedTemplates(t *testing.T) {
	tp, err := embeddedTemplates()
	if err != nil {
		t.Fatalf("embedded templates: %v", err)
	}
	if tp.Version == "" {
		t.Error("no version found")
	}
	byName := map[string]Policy{}
	for _, p := range tp.Policies {
		byName[p.Name] = p
	}
	if len(byName) < 500 {
		t.Fatalf("only %d policies", len(byName))
	}
	check := func(name, typ string) Policy {
		p, ok := byName[name]
		if !ok {
			t.Fatalf("%s missing", name)
		}
		if p.Type != typ {
			t.Errorf("%s: type %q, want %q", name, p.Type, typ)
		}
		if len(p.Supported) == 0 {
			t.Errorf("%s: no supported_on", name)
		}
		return p
	}
	if p := check("HomepageLocation", "string"); p.Example != "https://www.chromium.org" || !p.Recommendable || p.Category == "" {
		t.Errorf("HomepageLocation: %+v", p)
	}
	if p := check("RestoreOnStartup", "integer"); len(p.Enum) != 4 || p.Enum[0].Value != 5 {
		t.Errorf("RestoreOnStartup enum: %+v", p.Enum)
	}
	if p := check("HttpsOnlyMode", "string"); len(p.Enum) < 3 || p.Enum[0].Value != "allowed" {
		t.Errorf("HttpsOnlyMode enum: %+v", p.Enum)
	}
	if p := check("RestoreOnStartupURLs", "list"); p.Example == nil {
		t.Error("RestoreOnStartupURLs: no example")
	}
	if p := check("ExtensionSettings", "dict"); p.Example == nil {
		t.Error("ExtensionSettings: no example")
	}
	if p := check("BrowserSignin", "integer"); p.Example != 2 {
		t.Errorf("BrowserSignin example %v", p.Example)
	}
	check("DefaultSearchProviderEnabled", "boolean")
}

func TestWebFilesEmbedded(t *testing.T) {
	for _, f := range []string{"web/index.html", "web/app.js", "web/style.css"} {
		if _, err := fs.Stat(webFS, f); err != nil {
			t.Errorf("%s not embedded: %v", f, err)
		}
	}
}

func TestLocalOnly(t *testing.T) {
	h := localOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for host, want := range map[string]int{
		"127.0.0.1:8766": http.StatusOK,
		"localhost:8766": http.StatusOK,
		"[::1]:8766":     http.StatusOK,
		"evil.example":   http.StatusForbidden,
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("host %s: got %d, want %d", host, w.Code, want)
		}
	}
}
