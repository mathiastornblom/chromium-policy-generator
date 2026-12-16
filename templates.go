package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	templatesURL = "https://dl.google.com/dl/edgedl/chrome/policy/policy_templates.zip"
	policyList   = "common/html/en-US/chrome_policy_list.html"
)

//go:embed templates/chrome_policy_list.html.gz
var embeddedList []byte

type templatesCache struct {
	mu        sync.Mutex
	json      []byte
	source    string // "live" or "embedded"
	version   string
	count     int
	fetchedAt time.Time
	fetchErr  string
}

type templatesResult struct {
	json     []byte
	source   string
	version  string
	count    int
	fetchErr string
}

func (c *templatesCache) get(offline, refresh bool) (templatesResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.json != nil && !refresh {
		return c.result(), nil
	}
	c.fetchErr = ""
	if !offline {
		start := time.Now()
		t, err := fetchLive()
		if err == nil {
			if err = c.store(t, "live"); err == nil {
				log.Printf("downloaded policy templates %s (%d policies) in %s", t.Version, len(t.Policies), time.Since(start).Round(time.Millisecond))
				return c.result(), nil
			}
		}
		c.fetchErr = err.Error()
		log.Printf("could not download the policy templates, using the built-in copy: %v", err)
	}
	t, err := embeddedTemplates()
	if err != nil {
		return templatesResult{}, err
	}
	if err := c.store(t, "embedded"); err != nil {
		return templatesResult{}, err
	}
	return c.result(), nil
}

func (c *templatesCache) store(t *Templates, source string) error {
	data, err := jsonMarshal(t)
	if err != nil {
		return err
	}
	c.json, c.source, c.version, c.count, c.fetchedAt = data, source, t.Version, len(t.Policies), time.Now()
	return nil
}

func (c *templatesCache) result() templatesResult {
	return templatesResult{json: c.json, source: c.source, version: c.version, count: c.count, fetchErr: c.fetchErr}
}

func embeddedTemplates() (*Templates, error) {
	zr, err := gzip.NewReader(bytes.NewReader(embeddedList))
	if err != nil {
		return nil, err
	}
	doc, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	return ParsePolicyList(doc)
}

// fetchLive downloads the policy templates zip and parses the English policy list.
// The zip is over 100 MB, so it reads only the one file it needs with HTTP range
// requests, and falls back to a full download if the server does not allow that.
func fetchLive() (*Templates, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	ra, size, err := newRangeReader(client, templatesURL)
	var zr *zip.Reader
	if err == nil {
		zr, err = zip.NewReader(ra, size)
	}
	if err != nil {
		log.Printf("range download not possible (%v), downloading the whole zip", err)
		f, size, err2 := downloadToTemp(templatesURL)
		if err2 != nil {
			return nil, err2
		}
		defer os.Remove(f.Name())
		defer f.Close()
		if zr, err = zip.NewReader(f, size); err != nil {
			return nil, err
		}
	}
	for _, f := range zr.File {
		if f.Name != policyList {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		doc, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		if err != nil {
			return nil, err
		}
		return ParsePolicyList(doc)
	}
	return nil, fmt.Errorf("%s not found in the zip", policyList)
}

// rangeReader is an io.ReaderAt over HTTP range requests, reading ahead in
// large chunks so the zip reader needs only a handful of requests.
type rangeReader struct {
	client *http.Client
	url    string
	size   int64
	buf    []byte
	bufOff int64
}

const readAhead = 4 << 20

func newRangeReader(client *http.Client, url string) (*rangeReader, int64, error) {
	r := &rangeReader{client: client, url: url}
	// Fetch the last chunk first: it holds the zip's central directory, and the
	// Content-Range header tells the total size.
	resp, err := r.do("bytes=-" + fmt.Sprint(readAhead))
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	var start, end, total int64
	if _, err := fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &total); err != nil {
		return nil, 0, fmt.Errorf("bad Content-Range %q", resp.Header.Get("Content-Range"))
	}
	if r.buf, err = io.ReadAll(resp.Body); err != nil {
		return nil, 0, err
	}
	r.size, r.bufOff = total, start
	return r, total, nil
}

func (r *rangeReader) do(rng string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", rng)
	req.Header.Set("User-Agent", "chromium-policy-generator/"+version)
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s with Range: %s", r.url, resp.Status)
	}
	return resp, nil
}

func (r *rangeReader) ReadAt(p []byte, off int64) (int, error) {
	if off >= r.size {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && off < r.size {
		if off >= r.bufOff && off < r.bufOff+int64(len(r.buf)) {
			c := copy(p[n:], r.buf[off-r.bufOff:])
			n += c
			off += int64(c)
			continue
		}
		want := max(int64(len(p)-n), readAhead)
		end := min(off+want, r.size) - 1
		resp, err := r.do(fmt.Sprintf("bytes=%d-%d", off, end))
		if err != nil {
			return n, err
		}
		buf, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return n, err
		}
		if len(buf) == 0 {
			return n, io.ErrUnexpectedEOF
		}
		r.buf, r.bufOff = buf, off
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func downloadToTemp(url string) (*os.File, int64, error) {
	client := &http.Client{Timeout: 15 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "chromium-policy-generator/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	f, err := os.CreateTemp("", "policy_templates-*.zip")
	if err != nil {
		return nil, 0, err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, 1<<30))
	if err != nil {
		f.Close()
		os.Remove(f.Name())
		return nil, 0, err
	}
	if !strings.HasSuffix(resp.Header.Get("Content-Type"), "zip") && n < 1000 {
		f.Close()
		os.Remove(f.Name())
		return nil, 0, errors.New("download is not a zip file")
	}
	return f, n, nil
}
