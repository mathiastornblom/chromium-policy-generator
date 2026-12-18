package main

import (
	"encoding/json"
	"errors"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Policy is one policy as the web UI sees it.
type Policy struct {
	Name          string         `json:"name"`
	Caption       string         `json:"caption"`
	Category      string         `json:"category"`
	Type          string         `json:"type"` // boolean, string, integer, list, dict, external
	Enum          []EnumItem     `json:"enum,omitempty"`
	Supported     []Support      `json:"supported"`
	Description   []string       `json:"description"` // paragraphs; lines starting with "• " are bullets
	Example       any            `json:"example,omitempty"`
	Recommendable bool           `json:"recommendable"`
	Mandatory     bool           `json:"mandatory"` // false when the policy can only be recommended
	Deprecated    bool           `json:"deprecated"`
	Features      map[string]any `json:"features,omitempty"`
	AtomicGroup   string         `json:"atomicGroup,omitempty"`
	Locks         []Lock         `json:"locks,omitempty"` // other policies that make this one have no effect
	// ChromeOnly marks policies that only work in Google Chrome, not in Chromium (see chromeonly.go).
	ChromeOnly       bool   `json:"chromeOnly,omitempty"`
	ChromeOnlyReason string `json:"chromeOnlyReason,omitempty"`
}

// EnumItem is one allowed value of an int-enum or string-enum policy.
type EnumItem struct {
	Value   any    `json:"value"`
	Caption string `json:"caption"`
}

// Support is one "Supported on" line: platform since version, until version (0 = still supported).
type Support struct {
	Platform string `json:"platform"`
	Since    int    `json:"since"`
	Until    int    `json:"until,omitempty"`
}

// Templates is the parsed policy list.
type Templates struct {
	Version  string   `json:"version"`
	Policies []Policy `json:"policies"`
}

var (
	reVersion  = regexp.MustCompile(`<!--chrome version: ([0-9.]+)-->`)
	reHeading  = regexp.MustCompile(`<div style="margin-left: (\d+)px"><h([23])><a name="([^"]+)"/>([^<]*)</h[23]>`)
	reField    = regexp.MustCompile(`(?s)<dt style="font-weight: bold;">([^<]+):</dt><dd[^>]*>(.*?)</dd>`)
	reSupport  = regexp.MustCompile(`<li>[^<(]*\(([^)]*)\) since version\s+(\d+)(?: until version\s+(\d+))?</li>`)
	reTag      = regexp.MustCompile(`<[^>]+>`)
	reSpaces   = regexp.MustCompile(`[ \t\r\n]+`)
	reEnumLine = regexp.MustCompile(`^(&quot;.*?&quot;|-?\d+) = (.*)$`)
	reLinuxEx  = regexp.MustCompile(`(?s)<dt>Android/Linux:</dt><dd[^>]*>(.*?)</dd>`)
	reWinEx    = regexp.MustCompile(`(?s)<dt>Windows \(Windows clients\):</dt><dd[^>]*>(.*?)</dd>`)
	reGroup    = regexp.MustCompile(`atomic_groups#([A-Za-z0-9]+)`)
)

// ParsePolicyList parses chrome_policy_list.html from the policy templates zip.
func ParsePolicyList(doc []byte) (*Templates, error) {
	s := string(doc)
	t := &Templates{}
	if m := reVersion.FindStringSubmatch(s); m != nil {
		t.Version = m[1]
	}
	heads := reHeading.FindAllStringSubmatchIndex(s, -1)
	category := ""
	for i, h := range heads {
		margin := s[h[2]:h[3]]
		level := s[h[4]:h[5]]
		anchor := s[h[6]:h[7]]
		title := html.UnescapeString(strings.TrimSpace(s[h[8]:h[9]]))
		if level == "2" {
			category = title
			continue
		}
		end := len(s)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		cat := category
		if margin == "0" {
			cat = "Miscellaneous"
		}
		p, ok := parsePolicy(anchor, title, cat, s[h[1]:end])
		if ok {
			t.Policies = append(t.Policies, p)
		}
	}
	if len(t.Policies) < 100 {
		return nil, errors.New("policy list has too few policies; the file format may have changed")
	}
	sort.Slice(t.Policies, func(a, b int) bool { return t.Policies[a].Name < t.Policies[b].Name })
	addLocks(t.Policies)
	markChromeOnly(t.Policies)
	return t, nil
}

func parsePolicy(name, title, category, body string) (Policy, bool) {
	p := Policy{Name: name, Category: category, Mandatory: true}
	if strings.HasSuffix(title, "(Deprecated)") {
		p.Deprecated = true
	}
	if i := strings.Index(body, "<span>"); i >= 0 {
		if j := strings.Index(body[i:], "</span>"); j >= 0 {
			p.Caption = text(body[i+6 : i+j])
		}
	}
	fields := map[string]string{}
	for _, m := range reField.FindAllStringSubmatch(body, -1) {
		if _, seen := fields[m[1]]; !seen {
			fields[m[1]] = m[2]
		}
	}
	// "Description" and "Example value" contain nested <dd>, so cut them by hand.
	desc := between(body, `Description:</dt><dd>`, `</dd><dt style="font-weight: bold;">`)
	example := between(body, `Example value:</dt><dd>`, `<a href="#top">`)

	dt := text(fields["Data type"])
	switch {
	case strings.HasPrefix(dt, "Boolean"):
		p.Type = "boolean"
	case strings.HasPrefix(dt, "Integer"):
		p.Type = "integer"
	case strings.HasPrefix(dt, "String"):
		p.Type = "string"
	case strings.HasPrefix(dt, "List of strings"):
		p.Type = "list"
	case strings.HasPrefix(dt, "Dictionary"):
		p.Type = "dict"
	case strings.HasPrefix(dt, "External data reference"):
		p.Type = "external"
	default:
		return p, false
	}

	for _, m := range reSupport.FindAllStringSubmatch(fields["Supported on"], -1) {
		s := Support{Platform: platform(m[1])}
		s.Since, _ = strconv.Atoi(m[2])
		if m[3] != "" {
			s.Until, _ = strconv.Atoi(m[3])
		}
		p.Supported = append(p.Supported, s)
	}

	if f := text(fields["Supported features"]); f != "" {
		p.Features = map[string]any{}
		for _, part := range strings.Split(f, ",") {
			k, v, ok := strings.Cut(strings.TrimSpace(part), ":")
			if !ok {
				continue
			}
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			p.Features[k] = v == "Yes"
		}
		p.Recommendable = p.Features["Can Be Recommended"] == true
		if v, ok := p.Features["Can Be Mandatory"]; ok && v == false {
			p.Mandatory = false
		}
	}
	if m := reGroup.FindStringSubmatch(fields["Policy atomic group"]); m != nil {
		p.AtomicGroup = m[1]
	}

	// Enum values are listed as a trailing <ul> in the description.
	if p.Type == "integer" || p.Type == "string" || p.Type == "list" {
		if i := strings.LastIndex(desc, "<ul><li>"); i >= 0 && strings.HasSuffix(desc, "</li></ul>") {
			var items []EnumItem
			ok := true
			for _, li := range strings.Split(desc[i+8:len(desc)-10], "</li><li>") {
				m := reEnumLine.FindStringSubmatch(li)
				if m == nil {
					ok = false
					break
				}
				var v any
				if p.Type == "integer" {
					n, _ := strconv.Atoi(m[1])
					v = n
				} else {
					v = strings.TrimSuffix(strings.TrimPrefix(html.UnescapeString(m[1]), `"`), `"`)
				}
				items = append(items, EnumItem{Value: v, Caption: text(m[2])})
			}
			if ok && len(items) > 0 {
				p.Enum = items
				desc = desc[:i]
			}
		}
	}
	p.Description = paragraphs(desc)
	p.Example = parseExample(p.Type, example)
	return p, true
}

func platform(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "chromeos"):
		return "chromeos"
	case strings.HasPrefix(s, "windows"):
		return "windows"
	case strings.HasPrefix(s, "mac"):
		return "mac"
	}
	return s // linux, android, ios, fuchsia
}

func parseExample(typ, ex string) any {
	if ex == "" {
		return nil
	}
	head := ex
	if i := strings.Index(head, "<dl"); i >= 0 {
		head = head[:i]
	}
	head = html.UnescapeString(strings.TrimSpace(head))
	switch typ {
	case "boolean", "integer":
		// e.g. `0x00000001 (Windows), true (Linux), …`
		for _, part := range strings.Split(head, ", ") {
			v, where, _ := strings.Cut(part, " (")
			if where == "Windows)" && strings.HasPrefix(v, "0x") {
				n, err := strconv.ParseInt(v[2:], 16, 64)
				if err != nil {
					continue
				}
				if typ == "boolean" {
					return n != 0
				}
				return int(n)
			}
			var out any
			if json.Unmarshal([]byte(v), &out) == nil {
				if f, ok := out.(float64); ok {
					return int(f)
				}
				return out
			}
		}
	case "string":
		var out string
		if json.Unmarshal([]byte(head), &out) == nil {
			return out
		}
	case "list", "dict":
		if m := reLinuxEx.FindStringSubmatch(ex); m != nil {
			var out any
			if json.Unmarshal([]byte(html.UnescapeString(m[1])), &out) == nil {
				return out
			}
		}
		if m := reWinEx.FindStringSubmatch(ex); m != nil {
			w := html.UnescapeString(m[1])
			if typ == "dict" {
				if _, j, ok := strings.Cut(w, " = "); ok {
					var out any
					if json.Unmarshal([]byte(j), &out) == nil {
						return out
					}
				}
			} else {
				var list []any
				for _, line := range strings.Split(w, "\n") {
					_, v, ok := strings.Cut(line, " = ")
					var item any
					if ok && json.Unmarshal([]byte(v), &item) == nil {
						list = append(list, item)
					}
				}
				if list != nil {
					return list
				}
			}
		}
	}
	return nil
}

func between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	s = s[i+len(start):]
	if j := strings.Index(s, end); j >= 0 {
		return s[:j]
	}
	return s
}

// text turns an HTML fragment into plain text.
func text(h string) string {
	return strings.TrimSpace(reSpaces.ReplaceAllString(html.UnescapeString(reTag.ReplaceAllString(h, "")), " "))
}

// paragraphs splits description HTML into plain-text paragraphs and bullets.
func paragraphs(h string) []string {
	r := strings.NewReplacer("<p>", "\x00", "</p>", "\x00", "<ul>", "\x00", "</ul>", "\x00", "<li>", "\x00• ", "</li>", "\x00", "<br/>", "\x00", "<br>", "\x00")
	var out []string
	for _, part := range strings.Split(r.Replace(h), "\x00") {
		if t := text(part); t != "" && t != "•" {
			out = append(out, t)
		}
	}
	return out
}
