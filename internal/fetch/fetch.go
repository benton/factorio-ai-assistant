// Package fetch downloads pages from admin-allowlisted domains for the bot,
// and holds the Factorio blueprint strings found in them under short handles.
package fetch

import (
	"bytes"
	"compress/zlib"
	"container/list"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	maxHandles    = 32
	maxRedirects  = 3
	maxDecoded    = 4 << 20 // per candidate
	maxCandidates = 50
	requestWindow = 10 * time.Second
)

// BlueprintRef describes a blueprint string held under a handle.
type BlueprintRef struct {
	ID          string `json:"id"`
	Label       string `json:"label,omitempty"`
	Kind        string `json:"kind"`
	EntityCount int    `json:"entity_count"`
}

// maxTextBytes caps Result.Text; blueprint extraction still sees the whole body.
const maxTextBytes = 48 << 10

// Result is what Fetch returns.
type Result struct {
	URL         string `json:"url"`
	FinalURL    string `json:"final_url"`
	ContentType string `json:"content_type"`
	Text        string `json:"text"`
	Truncated   bool   `json:"truncated"`
	// TextTruncated is set when Text was cut at maxTextBytes (the body itself may be complete).
	TextTruncated bool `json:"text_truncated"`
	// BlueprintsDropped is set when blueprint strings past the per-page limits were removed from Text without a handle.
	BlueprintsDropped bool           `json:"blueprints_dropped,omitempty"`
	Blueprints        []BlueprintRef `json:"blueprints"`
}

// Fetcher fetches allowlisted pages. It is safe for concurrent use.
type Fetcher struct {
	allow    []string
	maxBytes int64
	client   *http.Client

	mu   sync.Mutex
	next int
	lru  *list.List // of *handle, front = newest
	byID map[string]*list.Element
}

type handle struct{ id, s string }

// New validates the allowlist (bare lowercase hostnames) and builds a Fetcher.
// A nil client gets a hardened default that refuses non-public addresses.
func New(allow []string, maxBytes int64, client *http.Client) (*Fetcher, error) {
	for _, d := range allow {
		if err := validDomain(d); err != nil {
			return nil, fmt.Errorf("fetch allowlist entry %q: %w", d, err)
		}
	}
	f := &Fetcher{allow: append([]string(nil), allow...), maxBytes: maxBytes, lru: list.New(), byID: map[string]*list.Element{}}
	if client == nil {
		client = &http.Client{Transport: &http.Transport{
			DialContext:           guardedDial,
			TLSHandshakeTimeout:   requestWindow,
			ResponseHeaderTimeout: requestWindow,
			DisableKeepAlives:     true,
		}}
	}
	cc := *client
	cc.Timeout = requestWindow
	cc.Jar = nil
	cc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return fmt.Errorf("more than %d redirects", maxRedirects)
		}
		return f.checkURL(req.URL)
	}
	f.client = &cc
	return f, nil
}

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

func validDomain(d string) error {
	if !domainRe.MatchString(d) || !strings.ContainsAny(d[strings.LastIndex(d, ".")+1:], "abcdefghijklmnopqrstuvwxyz") {
		return errors.New("must be a bare lowercase hostname such as example.com (no scheme, port, path or wildcard)")
	}
	return nil
}

// Allowed reports whether host is an allowlisted domain or a subdomain of one.
func (f *Fetcher) Allowed(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, d := range f.allow {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func (f *Fetcher) checkURL(u *url.URL) error {
	if u.Scheme != "https" {
		return fmt.Errorf("only https URLs may be fetched (got %q)", u.Scheme)
	}
	if u.User != nil {
		return errors.New("URLs with credentials are not allowed")
	}
	if p := u.Port(); p != "" && p != "443" {
		return fmt.Errorf("port %s is not allowed (https on 443 only)", p)
	}
	if !f.Allowed(u.Hostname()) {
		return fmt.Errorf("host %q is not in the allowed domains", u.Hostname())
	}
	return nil
}

// Fetch downloads rawURL and returns readable text plus blueprint handles.
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (Result, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return Result{}, fmt.Errorf("invalid URL %q", rawURL)
	}
	if err := f.checkURL(u); err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("User-Agent", "factorio-mcp")
	resp, err := f.client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("server answered %s", resp.Status)
	}
	ct := resp.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	if !okType(mt) {
		return Result{}, fmt.Errorf("content type %q is not supported (text, JSON and XML only)", mt)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, f.maxBytes+1))
	if err != nil {
		return Result{}, err
	}
	res := Result{URL: rawURL, FinalURL: resp.Request.URL.String(), ContentType: mt, Blueprints: []BlueprintRef{}}
	if int64(len(body)) > f.maxBytes {
		body, res.Truncated = body[:f.maxBytes], true
	}
	// Extract from the raw body, before tags are stripped: export strings
	// often sit in attributes or script JSON, which stripping would delete.
	text := f.extract(ctx, strings.ReplaceAll(string(body), `\/`, "/"), &res)
	if mt == "text/html" || mt == "application/xhtml+xml" {
		text = stripHTML(text)
	}
	if len(text) > maxTextBytes {
		cut := maxTextBytes
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text, res.TextTruncated = text[:cut], true
	}
	res.Text = text
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return res, nil
}

func okType(mt string) bool {
	return strings.HasPrefix(mt, "text/") || mt == "application/json" || mt == "application/xml" || strings.HasSuffix(mt, "+json") || strings.HasSuffix(mt, "+xml")
}

var (
	candRe   = regexp.MustCompile(`0e[A-Za-z][A-Za-z0-9+/=]{20,}`)
	dropRe   = regexp.MustCompile(`(?is)<(script|style)\b.*?</(script|style)\s*>`)
	commentR = regexp.MustCompile(`(?s)<!--.*?-->`)
	tagRe    = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRe  = regexp.MustCompile(`\s+`)
)

func stripHTML(s string) string {
	s = commentR.ReplaceAllString(s, " ")
	s = dropRe.ReplaceAllString(s, " ")
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
}

func (f *Fetcher) extract(ctx context.Context, text string, res *Result) string {
	budget := 4 * f.maxBytes // total decoded bytes for this page
	seen := 0
	return candRe.ReplaceAllStringFunc(text, func(c string) string {
		if seen >= maxCandidates || budget <= 0 || ctx.Err() != nil {
			res.BlueprintsDropped = true
			return "[blueprint not held]"
		}
		seen++
		ref, ok, over := inspect(c, &budget)
		if over {
			res.BlueprintsDropped = true
			return "[blueprint not held]"
		}
		if !ok {
			return c
		}
		ref.ID = f.store(c)
		res.Blueprints = append(res.Blueprints, ref)
		return "[blueprint " + ref.ID + "]"
	})
}

// inspect decodes an export string; ok is false if it is not one. It spends
// the decoded bytes it reads from budget.
func inspect(s string, budget *int64) (ref BlueprintRef, ok, over bool) {
	raw, err := base64.StdEncoding.DecodeString(s[1:])
	if err != nil {
		return BlueprintRef{}, false, false
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return BlueprintRef{}, false, false
	}
	defer zr.Close()
	limit := int64(maxDecoded)
	if *budget < limit {
		limit = *budget
	}
	js, err := io.ReadAll(io.LimitReader(zr, limit+1))
	*budget -= int64(len(js))
	if int64(len(js)) > limit {
		return BlueprintRef{}, false, true
	}
	if err != nil {
		return BlueprintRef{}, false, false
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(js, &top) != nil {
		return BlueprintRef{}, false, false
	}
	for _, kind := range []string{"blueprint", "blueprint_book", "deconstruction_planner", "upgrade_planner"} {
		body, ok := top[kind]
		if !ok {
			continue
		}
		var inner struct {
			Label    string            `json:"label"`
			Entities []json.RawMessage `json:"entities"`
		}
		_ = json.Unmarshal(body, &inner)
		ref = BlueprintRef{Label: inner.Label, Kind: kind}
		if kind == "blueprint" {
			ref.EntityCount = len(inner.Entities)
		}
		return ref, true, false
	}
	return BlueprintRef{}, false, false
}

func (f *Fetcher) store(s string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	id := "f" + strconv.Itoa(f.next)
	f.byID[id] = f.lru.PushFront(&handle{id, s})
	for f.lru.Len() > maxHandles {
		old := f.lru.Remove(f.lru.Back()).(*handle)
		delete(f.byID, old.id)
	}
	return id
}

// Blueprint returns the exact string held under a handle.
func (f *Fetcher) Blueprint(id string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.byID[id]
	if !ok {
		return "", false
	}
	f.lru.MoveToFront(e)
	return e.Value.(*handle).s, true
}

var special = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4",
		"::/96", "fec0::/10", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32",
		"2002::/16", "fc00::/7", "fe80::/10", "ff00::/8",
	} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

// checkAddr allows only global unicast addresses outside special-purpose ranges.
func checkAddr(a netip.Addr) error {
	a = a.Unmap()
	if a.IsGlobalUnicast() {
		ok := true
		for _, p := range special {
			if p.Contains(a) {
				ok = false
				break
			}
		}
		if ok {
			return nil
		}
	}
	return fmt.Errorf("address %s is not a public address", a)
}

// guardDial runs for the exact address about to be dialed, so a DNS answer
// that changes between lookup and connect cannot bypass the check.
func guardDial(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	return checkAddr(ap.Addr())
}

func guardedDial(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Control: guardDial}
	return d.DialContext(ctx, network, addr)
}

// Domains returns the allowlisted domains.
func (f *Fetcher) Domains() []string { return append([]string(nil), f.allow...) }
