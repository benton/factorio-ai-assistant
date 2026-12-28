package fetch

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"unicode/utf8"
)

func bpString(t *testing.T, js string) string {
	t.Helper()
	var buf bytes.Buffer
	w, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	w.Write([]byte(js))
	w.Close()
	return "0" + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// setup starts a TLS server and a fetcher allowing "example.com" whose client
// sends every request to that server.
func setup(t *testing.T, h http.HandlerFunc, max int64) (*Fetcher, *httptest.Server) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	c := srv.Client()
	tr := c.Transport.(*http.Transport)
	addr := srv.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, addr)
	}
	f, err := New([]string{"example.com"}, max, c)
	if err != nil {
		t.Fatal(err)
	}
	return f, srv
}

func TestAllowed(t *testing.T) {
	f, err := New([]string{"example.com"}, 1024, nil)
	if err != nil {
		t.Fatal(err)
	}
	for h, want := range map[string]bool{
		"example.com": true, "www.example.com": true, "A.B.Example.com": true,
		"evilexample.com": false, "example.com.evil.org": false, "com": false, "": false,
	} {
		if got := f.Allowed(h); got != want {
			t.Errorf("Allowed(%q)=%v", h, got)
		}
	}
}

func TestNewRejectsBadEntries(t *testing.T) {
	for _, e := range []string{"https://example.com", "example.com:443", "example.com/x", "*.example.com", "Example.com", "a b", "nodot"} {
		if _, err := New([]string{e}, 1024, nil); err == nil {
			t.Errorf("accepted %q", e)
		}
	}
}

func TestFetchBasicAndHTML(t *testing.T) {
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<html><head><style>p{color:red}</style><script>alert(1)</script></head><body><h1>Title &amp; more</h1><p>Hello   <b>world</b></p></body></html>`))
	}, 1<<20)
	res, err := f.Fetch(context.Background(), "https://example.com/x")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Text, "alert") || strings.Contains(res.Text, "color") || strings.Contains(res.Text, "<") {
		t.Fatalf("not stripped: %q", res.Text)
	}
	if !strings.Contains(res.Text, "Title & more") || !strings.Contains(res.Text, "Hello world") {
		t.Fatalf("text %q", res.Text)
	}
}

func TestHTTPRefused(t *testing.T) {
	f, _ := setup(t, func(http.ResponseWriter, *http.Request) {}, 1024)
	if _, err := f.Fetch(context.Background(), "http://example.com/"); err == nil {
		t.Fatal("http accepted")
	}
	if _, err := f.Fetch(context.Background(), "https://evil.org/"); err == nil || !strings.Contains(err.Error(), "evil.org") {
		t.Fatalf("err %v", err)
	}
}

func TestRedirectToDisallowedHost(t *testing.T) {
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.org/x", http.StatusFound)
	}, 1024)
	_, err := f.Fetch(context.Background(), "https://example.com/")
	if err == nil || !strings.Contains(err.Error(), "evil.org") {
		t.Fatalf("err %v", err)
	}
}

func TestTooManyRedirects(t *testing.T) {
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/again", http.StatusFound)
	}, 1024)
	if _, err := f.Fetch(context.Background(), "https://example.com/"); err == nil {
		t.Fatal("loop accepted")
	}
}

func TestRedirectWithinAllowed(t *testing.T) {
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			http.Redirect(w, r, "https://www.example.com/b", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("ok"))
	}, 1024)
	res, err := f.Fetch(context.Background(), "https://example.com/a")
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalURL != "https://www.example.com/b" || res.Text != "ok" {
		t.Fatalf("%+v", res)
	}
}

func TestSizeCap(t *testing.T) {
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte(strings.Repeat("a", 5000)))
	}, 1024)
	res, err := f.Fetch(context.Background(), "https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || len(res.Text) != 1024 {
		t.Fatalf("truncated=%v len=%d", res.Truncated, len(res.Text))
	}
}

func TestRejectedContentType(t *testing.T) {
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("x"))
	}, 1024)
	if _, err := f.Fetch(context.Background(), "https://example.com/"); err == nil || !strings.Contains(err.Error(), "image/png") {
		t.Fatalf("err %v", err)
	}
}

func TestBlueprintExtraction(t *testing.T) {
	bp := bpString(t, `{"blueprint":{"label":"Smelter","entities":[{"name":"a"},{"name":"b"}],"item":"blueprint"}}`)
	book := bpString(t, `{"blueprint_book":{"label":"Book","blueprints":[]}}`)
	garbage := "0eN" + strings.Repeat("A", 40)
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<p>Here: " + bp + "</p><pre>" + book + "</pre><p>" + garbage + "</p>"))
	}, 1<<20)
	res, err := f.Fetch(context.Background(), "https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Blueprints) != 2 {
		t.Fatalf("%+v", res.Blueprints)
	}
	b0 := res.Blueprints[0]
	if b0.ID != "f1" || b0.Label != "Smelter" || b0.Kind != "blueprint" || b0.EntityCount != 2 {
		t.Fatalf("%+v", b0)
	}
	if res.Blueprints[1].Kind != "blueprint_book" || res.Blueprints[1].EntityCount != 0 {
		t.Fatalf("%+v", res.Blueprints[1])
	}
	if strings.Contains(res.Text, bp) || !strings.Contains(res.Text, "[blueprint f1]") || !strings.Contains(res.Text, garbage) {
		t.Fatalf("text %q", res.Text)
	}
	if s, ok := f.Blueprint("f1"); !ok || s != bp {
		t.Fatal("handle lookup")
	}
	if _, ok := f.Blueprint("f99"); ok {
		t.Fatal("unknown handle")
	}
}

func TestHandleLRU(t *testing.T) {
	f, _ := New([]string{"example.com"}, 1024, nil)
	var first string
	for i := 0; i < 40; i++ {
		id := f.store("s" + string(rune('a'+i%26)) + strings.Repeat("x", i))
		if i == 0 {
			first = id
		}
	}
	if _, ok := f.Blueprint(first); ok {
		t.Fatal("oldest not evicted")
	}
	if _, ok := f.Blueprint("f40"); !ok {
		t.Fatal("newest missing")
	}
}

func TestAddrGuard(t *testing.T) {
	denied := []string{
		"0.0.0.1", "10.1.2.3", "100.64.0.1", "127.0.0.1", "169.254.1.1", "172.16.0.1", "192.0.0.1", "192.0.2.1",
		"192.168.1.1", "198.18.0.1", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "64:ff9b::1", "64:ff9b:1::1", "100::1", "2001::1", "2001:db8::1", "2002::1", "fc00::1", "fd12::1", "fe80::1", "ff02::1",
		"::7f00:1", "fec0::1", "::ffff:10.0.0.1", "::ffff:127.0.0.1",
	}
	for _, s := range denied {
		if err := checkAddr(netip.MustParseAddr(s)); err == nil {
			t.Errorf("%s allowed", s)
		}
	}
	for _, s := range []string{"93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946", "::ffff:93.184.216.34"} {
		if err := checkAddr(netip.MustParseAddr(s)); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	if err := guardDial("tcp", "127.0.0.1:443", nil); err == nil {
		t.Error("guardDial allowed loopback")
	}
}

func TestDecodeBudget(t *testing.T) {
	// Each candidate decodes to ~3 MiB of JSON whitespace-padded blueprint.
	big := bpString(t, `{"blueprint":{"label":"x","pad":"`+strings.Repeat("a", 3<<20)+`"}}`)
	var sb strings.Builder
	for i := 0; i < 10; i++ {
		sb.WriteString(big + " ")
	}
	f, _ := New([]string{"example.com"}, 2<<20, nil) // budget 8 MiB: at most 2 fit
	var res Result
	f.extract(context.Background(), sb.String(), &res)
	if len(res.Blueprints) == 0 || len(res.Blueprints) > 2 {
		t.Fatalf("accepted %d", len(res.Blueprints))
	}
}

func TestCandidateCap(t *testing.T) {
	bp := bpString(t, `{"blueprint":{"label":"s","entities":[]}}`)
	f, _ := New([]string{"example.com"}, 1<<20, nil)
	var res Result
	out := f.extract(context.Background(), strings.Repeat(bp+" ", 80), &res)
	if len(res.Blueprints) != maxCandidates || strings.Contains(out, bp) {
		t.Fatalf("got %d", len(res.Blueprints))
	}
}

func TestCancelledContextStopsExtraction(t *testing.T) {
	bp := bpString(t, `{"blueprint":{"label":"s","entities":[]}}`)
	f, _ := New([]string{"example.com"}, 1<<20, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var res Result
	f.extract(ctx, bp, &res)
	if len(res.Blueprints) != 0 {
		t.Fatal("extracted after cancel")
	}
}

func TestExtractionFromAttributesAndScripts(t *testing.T) {
	var bp string
	for i := 0; !strings.Contains(bp, "/"); i++ {
		bp = bpString(t, `{"blueprint":{"label":"A`+strings.Repeat("?", i)+`","entities":[{"name":"a"}]}}`)
	}
	esc := strings.ReplaceAll(bp, "/", `\/`)
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<button data-clipboard-text="` + bp + `">Copy</button><script>var d={"s":"` + esc + `"}</script>`))
	}, 1<<20)
	res, err := f.Fetch(context.Background(), "https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Blueprints) != 2 {
		t.Fatalf("%+v", res.Blueprints)
	}
	for _, b := range res.Blueprints {
		if s, ok := f.Blueprint(b.ID); !ok || s != bp {
			t.Fatalf("%s: %q", b.ID, s)
		}
	}
}

func TestUserinfoAndPortRefused(t *testing.T) {
	f, _ := setup(t, func(http.ResponseWriter, *http.Request) {}, 1024)
	for _, u := range []string{"https://user:pw@example.com/", "https://user@example.com/", "https://example.com:8443/", "https://example.com:80/"} {
		if _, err := f.Fetch(context.Background(), u); err == nil {
			t.Errorf("accepted %s", u)
		}
	}
}

func TestNumericTLDRejected(t *testing.T) {
	for _, e := range []string{"1.2.3.4", "10.0.0.1", "example.123"} {
		if _, err := New([]string{e}, 1024, nil); err == nil {
			t.Errorf("accepted %q", e)
		}
	}
}

func TestDroppedBlueprintsAreNotShown(t *testing.T) {
	bp := bpString(t, `{"blueprint":{"label":"s","entities":[]}}`)
	f, _ := New([]string{"example.com"}, 1<<20, nil)
	var res Result
	out := f.extract(context.Background(), strings.Repeat(bp+" ", maxCandidates+5), &res)
	if !res.BlueprintsDropped || strings.Count(out, "[blueprint not held]") != 5 || strings.Count(out, bp) != 0 {
		t.Fatalf("dropped=%v", res.BlueprintsDropped)
	}
}

func TestDefaultClientUsesGuardedDialer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	f, _ := New([]string{"example.com"}, 1024, nil)
	tr := f.client.Transport.(*http.Transport)
	_, err = tr.DialContext(context.Background(), "tcp", ln.Addr().String())
	if err == nil || !strings.Contains(err.Error(), "not a public address") {
		t.Fatalf("err %v", err)
	}
}

func TestTextCap(t *testing.T) {
	bp := bpString(t, `{"blueprint":{"item":"blueprint","entities":[{"entity_number":1,"name":"wooden-chest","position":{"x":0,"y":0}}]}}`)
	// Multi-byte runes so a byte cut would split one; blueprint sits past the cap.
	body := strings.Repeat("é", 40000) + " " + bp
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte(body))
	}, 1<<20)
	res, err := f.Fetch(context.Background(), "https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	if !res.TextTruncated || res.Truncated {
		t.Fatalf("text_truncated=%v truncated=%v", res.TextTruncated, res.Truncated)
	}
	if len(res.Text) > maxTextBytes || !utf8.ValidString(res.Text) {
		t.Fatalf("len=%d valid=%v", len(res.Text), utf8.ValidString(res.Text))
	}
	if len(res.Blueprints) != 1 {
		t.Fatalf("blueprint past the cap lost: %v", res.Blueprints)
	}
}

func TestTextUnderCapNotFlagged(t *testing.T) {
	f, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("short"))
	}, 1<<20)
	res, err := f.Fetch(context.Background(), "https://example.com/")
	if err != nil || res.TextTruncated || res.Text != "short" {
		t.Fatalf("%+v %v", res, err)
	}
}
