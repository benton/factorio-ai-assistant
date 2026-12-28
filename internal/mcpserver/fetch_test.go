package mcpserver

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bentonroberts.com/factorio/mcp/internal/chat"
	"bentonroberts.com/factorio/mcp/internal/domain"
	"bentonroberts.com/factorio/mcp/internal/fetch"
)

type strGame struct {
	fakeGame
	gotString string
}

func (g *strGame) PutStringInCursor(_ context.Context, _ domain.PlayerIndex, s string) (int, error) {
	g.gotString = s
	return 2, nil
}

func fetchSession(t *testing.T, g domain.GamePort) (*mcp.ClientSession, string, *domain.PlayerIndex) {
	t.Helper()
	var buf bytes.Buffer
	w, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	w.Write([]byte(`{"blueprint":{"label":"Smelter","entities":[{"name":"a"},{"name":"b"}]}}`))
	w.Close()
	bp := "0" + base64.StdEncoding.EncodeToString(buf.Bytes())
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("see " + bp))
	}))
	t.Cleanup(srv.Close)
	c := srv.Client()
	addr := srv.Listener.Addr().String()
	c.Transport.(*http.Transport).DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, addr)
	}
	f, err := fetch.New([]string{"example.com"}, 1<<20, c)
	if err != nil {
		t.Fatal(err)
	}
	cur := new(domain.PlayerIndex)
	*cur = 1
	cs := connectOpts(t, g, Options{Channel: true, Fetcher: f,
		Requester: func(p domain.PlayerIndex) (chat.Requester, bool) {
			r, ok := people[p]
			return r, ok && p == *cur
		}})
	return cs, bp, cur
}

func TestFetchToolAbsentWithoutFetcher(t *testing.T) {
	res, _ := connect(t, &fakeGame{}).ListTools(context.Background(), nil)
	if strings.Contains(toolNames(res), "fetch_url") {
		t.Fatal(toolNames(res))
	}
}

func TestFetchRequesterMismatch(t *testing.T) {
	cs, _, cur := fetchSession(t, &strGame{})
	*cur = 2
	out, isErr := call(t, cs, "fetch_url", map[string]any{"player_index": 1, "url": "https://example.com/"})
	if !isErr || !strings.Contains(out, "not_allowed") {
		t.Fatal(out)
	}
}

func TestFetchAndPutHandle(t *testing.T) {
	g := &strGame{}
	cs, bp, _ := fetchSession(t, g)
	out, isErr := call(t, cs, "fetch_url", map[string]any{"player_index": 1, "url": "https://example.com/"})
	if isErr || !strings.Contains(out, `[blueprint f1]`) || strings.Contains(out, bp) || !strings.Contains(out, `Smelter`) {
		t.Fatalf("%v %s", isErr, out)
	}
	out, isErr = call(t, cs, "put_in_cursor", map[string]any{"player_index": 1, "fetched": "f1"})
	if isErr || g.gotString != bp || !strings.Contains(out, "2") {
		t.Fatalf("%v %s got=%q", isErr, out, g.gotString)
	}
	out, isErr = call(t, cs, "put_in_cursor", map[string]any{"player_index": 1, "fetched": "f9"})
	if !isErr || !strings.Contains(out, "f9") {
		t.Fatalf("%v %s", isErr, out)
	}
	out, isErr = call(t, cs, "put_in_cursor", map[string]any{"player_index": 1, "fetched": "f1", "library_path": "1"})
	if !isErr || !strings.Contains(out, "exactly one of entities, library_path or fetched") {
		t.Fatalf("%v %s", isErr, out)
	}
}

func TestFetchedWithoutFetcherIsError(t *testing.T) {
	out, isErr := call(t, connect(t, &strGame{}), "put_in_cursor", map[string]any{"player_index": 1, "fetched": "f1"})
	if !isErr {
		t.Fatal(out)
	}
}

func TestFetchInstructions(t *testing.T) {
	f, _ := fetch.New([]string{"example.com", "wiki.org"}, 1024, nil)
	s := Instructions(Options{Channel: true, Fetcher: f, Requester: func(domain.PlayerIndex) (chat.Requester, bool) { return chat.Requester{}, false }})
	for _, w := range []string{"example.com", "wiki.org", "untrusted", "fetched"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
}
