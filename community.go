package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// Templates are named, ready-made policy sets from the community repository
// github.com/mathiastornblom/browser-policy-templates. The program downloads the
// chromium folder's index.json when it starts and falls back to the copy built
// into the program (community/chromium.json) when it can't.
const defaultCommunityURL = "https://raw.githubusercontent.com/mathiastornblom/browser-policy-templates/main/chromium/index.json"

// communityRepo is shown in the page, so people can find and contribute templates.
const communityRepo = "https://github.com/mathiastornblom/browser-policy-templates"

// communityURL can be changed with -community-url, for example to use a fork.
var communityURL = defaultCommunityURL

//go:embed community/chromium.json
var embeddedCommunity []byte

// CommunityTemplate is one template. Values are checked against the policy
// templates in the page before they are used, so they stay plain JSON here.
type CommunityTemplate struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	Tags        []string                   `json:"tags,omitempty"`
	Author      string                     `json:"author,omitempty"`
	Browsers    []string                   `json:"browsers,omitempty"`
	MinVersion  int                        `json:"minVersion,omitempty"`
	Review      []string                   `json:"review,omitempty"`
	Notes       string                     `json:"notes,omitempty"`
	Policies    map[string]json.RawMessage `json:"policies,omitempty"`
	Recommended map[string]json.RawMessage `json:"recommended,omitempty"`
}

type communityIndex struct {
	Schema    int                 `json:"schema"`
	Templates []CommunityTemplate `json:"templates"`
}

// CommunityResult is what /api/community-templates returns.
type CommunityResult struct {
	Source    string              `json:"source"` // live or embedded
	URL       string              `json:"url"`
	Repo      string              `json:"repo"`
	Reason    string              `json:"reason,omitempty"` // why the download failed
	FetchedAt time.Time           `json:"fetchedAt,omitzero"`
	Templates []CommunityTemplate `json:"templates"`
}

// parseCommunity reads an index file and drops templates that are not usable.
func parseCommunity(data []byte) ([]CommunityTemplate, error) {
	var idx communityIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("%w: %v", errParse, err)
	}
	if idx.Schema != 1 {
		return nil, fmt.Errorf("%w: unknown template index schema %d", errParse, idx.Schema)
	}
	out := make([]CommunityTemplate, 0, len(idx.Templates))
	seen := map[string]bool{}
	for _, t := range idx.Templates {
		if t.ID == "" || t.Name == "" || seen[t.ID] || len(t.Policies)+len(t.Recommended) == 0 {
			continue
		}
		seen[t.ID] = true
		out = append(out, t)
	}
	return out, nil
}

type communityCache struct {
	mu     sync.Mutex
	result *CommunityResult
}

func (c *communityCache) get(offline, refresh bool) (*CommunityResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.result != nil && !refresh {
		return c.result, nil
	}
	res := &CommunityResult{URL: communityURL, Repo: communityRepo}
	if !offline {
		list, err := fetchCommunity()
		if err == nil {
			res.Source, res.Templates, res.FetchedAt = "live", list, time.Now()
			c.result = res
			log.Printf("downloaded %d community templates", len(list))
			return res, nil
		}
		res.Reason = friendlyErrorFor(communityURL, err)
		log.Printf("could not download the community templates, using the built-in copy: %s (%v)", res.Reason, err)
	}
	list, err := parseCommunity(embeddedCommunity)
	if err != nil {
		return nil, err
	}
	res.Source, res.Templates = "embedded", list
	c.result = res
	return res, nil
}

func fetchCommunity() ([]CommunityTemplate, error) {
	client := newHTTPClient(15 * time.Second)
	req, err := http.NewRequest(http.MethodGet, communityURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "chromium-policy-generator/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &httpStatusError{code: resp.StatusCode, url: communityURL}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	list, err := parseCommunity(data)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("the template index is empty")
	}
	return list, nil
}
