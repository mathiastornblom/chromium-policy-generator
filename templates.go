package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	defaultTemplatesURL = "https://dl.google.com/dl/edgedl/chrome/policy/policy_templates.zip"
	policyList          = "common/html/en-US/chrome_policy_list.html"
)

// templatesURL can be changed with -templates-url, for example to use a local mirror.
var templatesURL = defaultTemplatesURL

// downloaded counts the bytes received during the current download.
var downloaded atomic.Int64

// DownloadStatus is what the page shows about the policy templates download.
type DownloadStatus struct {
	State     string    `json:"state"` // idle, downloading, live, embedded
	Offline   bool      `json:"offline"`
	URL       string    `json:"url"`
	Started   time.Time `json:"started,omitzero"`
	Finished  time.Time `json:"finished,omitzero"`
	Bytes     int64     `json:"bytes"`
	Elapsed   float64   `json:"elapsed"` // seconds
	Version   string    `json:"version,omitempty"`
	Policies  int       `json:"policies,omitempty"`
	Reason    string    `json:"reason,omitempty"` // plain-language reason the download failed
	Detail    string    `json:"detail,omitempty"` // the technical error
	Embedded  string    `json:"embedded,omitempty"`
	FetchedAt time.Time `json:"fetchedAt,omitzero"`
}

func newHTTPClient(timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone() // keeps HTTPS_PROXY / HTTP_PROXY support
	tr.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	tr.TLSHandshakeTimeout = 10 * time.Second
	tr.ResponseHeaderTimeout = 20 * time.Second
	c := &http.Client{Timeout: timeout, Transport: tr}
	if newHTTPClientHook != nil {
		newHTTPClientHook(c)
	}
	return c
}

// newHTTPClientHook lets tests change the HTTP clients, for example to trust a test server.
var newHTTPClientHook func(*http.Client)

// friendlyError explains a download error in plain language.
func friendlyError(err error) string { return friendlyErrorFor(templatesURL, err) }

// friendlyErrorFor explains an error downloading from rawURL in plain language.
func friendlyErrorFor(rawURL string, err error) string {
	host := "the download server"
	if u, e := url.Parse(rawURL); e == nil && u.Host != "" {
		host = u.Host
	}
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	var httpErr *httpStatusError
	var netErr net.Error
	switch {
	case errors.As(err, &dnsErr):
		return fmt.Sprintf("Could not look up %s. The computer may be offline, or DNS is blocked.", host)
	case errors.As(err, &certErr), errors.As(err, &unknownAuth):
		return fmt.Sprintf("The secure connection to %s was not trusted. A proxy or firewall that inspects HTTPS traffic may be in the way.", host)
	case errors.As(err, &httpErr):
		switch httpErr.code {
		case http.StatusProxyAuthRequired:
			return "A proxy server asks for a login (HTTP 407). Set HTTPS_PROXY with credentials, or download on another network."
		case http.StatusForbidden, http.StatusUnavailableForLegalReasons:
			return fmt.Sprintf("Access to %s was refused (HTTP %d). A proxy or web filter may be blocking it.", host, httpErr.code)
		}
		return fmt.Sprintf("%s answered with an error (HTTP %d).", host, httpErr.code)
	case errors.Is(err, syscall.ECONNREFUSED):
		return fmt.Sprintf("The connection to %s was refused. A firewall may be blocking it.", host)
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return fmt.Sprintf("The connection to %s was cut off. A firewall or proxy may be blocking it.", host)
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "There is no network route to the internet. The computer may be offline."
	case errors.As(err, &netErr) && netErr.Timeout():
		return fmt.Sprintf("The connection to %s timed out. A firewall may be silently blocking it, or the network is very slow.", host)
	case errors.Is(err, errParse) && rawURL == templatesURL:
		return "The policy templates were downloaded but could not be read. Their format may have changed."
	case errors.Is(err, errParse):
		return "The file was downloaded but could not be read. Its format may have changed."
	}
	return fmt.Sprintf("The download from %s failed.", host)
}

type httpStatusError struct {
	code int
	url  string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("GET %s: HTTP %d %s", e.url, e.code, http.StatusText(e.code))
}

var errParse = errors.New("could not parse the policy list")

//go:embed templates/chrome_policy_list.html.gz
var embeddedList []byte

type templatesCache struct {
	stMu   sync.Mutex
	status DownloadStatus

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
	var reason, detail string
	if !offline {
		start := time.Now()
		downloaded.Store(0)
		c.setStatus(func(s *DownloadStatus) {
			*s = DownloadStatus{State: "downloading", URL: templatesURL, Started: start}
		})
		t, err := fetchLive()
		if err == nil {
			if err = c.store(t, "live"); err == nil {
				log.Printf("downloaded policy templates %s (%d policies, %.1f MB) in %s", t.Version, len(t.Policies), float64(downloaded.Load())/1e6, time.Since(start).Round(time.Millisecond))
				c.setStatus(func(s *DownloadStatus) {
					s.State, s.Finished, s.Version, s.Policies, s.FetchedAt = "live", time.Now(), t.Version, len(t.Policies), time.Now()
				})
				return c.result(), nil
			}
		}
		reason, detail = friendlyError(err), err.Error()
		c.fetchErr = reason
		log.Printf("could not download the policy templates, using the built-in copy: %s (%v)", reason, err)
	}
	t, err := embeddedTemplates()
	if err != nil {
		return templatesResult{}, err
	}
	if err := c.store(t, "embedded"); err != nil {
		return templatesResult{}, err
	}
	c.setStatus(func(s *DownloadStatus) {
		s.State, s.Offline, s.URL, s.Finished = "embedded", offline, templatesURL, time.Now()
		s.Reason, s.Detail, s.Version, s.Policies = reason, detail, t.Version, len(t.Policies)
	})
	return c.result(), nil
}

func (c *templatesCache) setStatus(f func(*DownloadStatus)) {
	c.stMu.Lock()
	defer c.stMu.Unlock()
	f(&c.status)
}

// Status reports the download state without waiting for a download to finish.
func (c *templatesCache) Status() DownloadStatus {
	c.stMu.Lock()
	defer c.stMu.Unlock()
	s := c.status
	if s.State == "" {
		s.State = "idle"
	}
	s.Bytes = downloaded.Load()
	if !s.Started.IsZero() {
		end := s.Finished
		if end.IsZero() || s.State == "downloading" {
			end = time.Now()
		}
		s.Elapsed = end.Sub(s.Started).Seconds()
	}
	return s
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

func parseOrWrap(doc []byte) (*Templates, error) {
	t, err := ParsePolicyList(doc)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errParse, err)
	}
	return t, nil
}

// fetchLive downloads the policy templates zip and parses the English policy list.
// The zip is over 100 MB, so it reads only the one file it needs with HTTP range
// requests, and falls back to a full download if the server does not allow that.
func fetchLive() (*Templates, error) {
	client := newHTTPClient(60 * time.Second)
	ra, size, err := newRangeReader(client, templatesURL)
	var zr *zip.Reader
	if err == nil {
		zr, err = zip.NewReader(ra, size)
	}
	var hs *httpStatusError
	if err != nil && (errors.As(err, &hs) && hs.code != http.StatusOK && hs.code != http.StatusRequestedRangeNotSatisfiable || isNetworkError(err)) {
		// The server could not be reached at all; a full download would fail the same way.
		return nil, err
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
		return parseOrWrap(doc)
	}
	return nil, fmt.Errorf("%w: %s not found in the zip", errParse, policyList)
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
	if r.buf, err = io.ReadAll(countingReader{resp.Body}); err != nil {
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
		return nil, &httpStatusError{code: resp.StatusCode, url: r.url}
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
		buf, err := io.ReadAll(countingReader{resp.Body})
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
	client := newHTTPClient(15 * time.Minute)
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
		return nil, 0, &httpStatusError{code: resp.StatusCode, url: url}
	}
	f, err := os.CreateTemp("", "policy_templates-*.zip")
	if err != nil {
		return nil, 0, err
	}
	n, err := io.Copy(f, io.LimitReader(countingReader{resp.Body}, 1<<30))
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

// countingReader adds the bytes it reads to the download counter.
type countingReader struct{ r io.Reader }

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	downloaded.Add(int64(n))
	return n, err
}

// isNetworkError reports errors where the server could not be reached at all.
func isNetworkError(err error) bool {
	var netErr net.Error
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	return errors.As(err, &netErr) || errors.As(err, &dnsErr) || errors.As(err, &certErr) || errors.As(err, &unknownAuth) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET)
}
