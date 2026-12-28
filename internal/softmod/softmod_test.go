package softmod

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

const freeplay = "require('__base__/script/freeplay/control.lua')\n"

func fixture(t *testing.T, ctl string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range []struct{ name, body string }{
		{"world/control.lua", ctl},
		{"world/level.dat0", strings.Repeat("map", 1000)},
		{"world/locale/en/freeplay.cfg", "[x]\n"},
	} {
		f, err := w.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(e.body))
	}
	w.Close()
	return buf.Bytes()
}

func entries(t *testing.T, b []byte) map[string]string {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range r.File {
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(body)
	}
	return out
}

func TestInjectAddsBlockAndFiles(t *testing.T) {
	orig := fixture(t, freeplay)
	got, err := Inject(orig)
	if err != nil {
		t.Fatal(err)
	}
	e := entries(t, got)
	if !strings.HasPrefix(e["world/control.lua"], freeplay) || !strings.Contains(e["world/control.lua"], `require("event_handler").add_lib(require("fmcp.init"))`) {
		t.Fatalf("control.lua = %q", e["world/control.lua"])
	}
	for _, n := range []string{"world/fmcp/init.lua", "world/fmcp/api.lua", "world/fmcp/chat.lua"} {
		if e[n] == "" {
			t.Errorf("missing %s", n)
		}
	}
	if e["world/level.dat0"] != strings.Repeat("map", 1000) {
		t.Error("level.dat0 changed")
	}
}

func TestInjectIsIdempotent(t *testing.T) {
	once, err := Inject(fixture(t, freeplay))
	if err != nil {
		t.Fatal(err)
	}
	twice, err := Inject(once)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(once, twice) {
		t.Fatal("second inject changed the bytes")
	}
}

func TestRemoveRestoresOriginal(t *testing.T) {
	orig := fixture(t, freeplay)
	inj, _ := Inject(orig)
	got, err := Remove(inj)
	if err != nil {
		t.Fatal(err)
	}
	want, have := entries(t, orig), entries(t, got)
	if len(want) != len(have) {
		t.Fatalf("entries: want %d got %d", len(want), len(have))
	}
	for n, b := range want {
		if have[n] != b {
			t.Errorf("%s: want %q got %q", n, b, have[n])
		}
	}
}

func TestInjectRefusesCustomScenario(t *testing.T) {
	if _, err := Inject(fixture(t, "script.on_init(function() end)\n")); !errors.Is(err, ErrNoEventHandler) {
		t.Fatalf("err = %v", err)
	}
}

func TestCheck(t *testing.T) {
	orig := fixture(t, freeplay)
	if st, err := Check(orig); err != nil || st != Absent {
		t.Fatalf("plain save: %v %v", st, err)
	}
	inj, _ := Inject(orig)
	if st, err := Check(inj); err != nil || st != Current {
		t.Fatalf("injected save: %v %v", st, err)
	}
	// Same files, different zip layout (Factorio rewrites the zip on save): still current.
	e := entries(t, inj)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, n := range []string{"world/fmcp/init.lua", "world/control.lua"} {
		f, _ := w.Create(n)
		f.Write([]byte(e[n]))
	}
	for n, b := range e {
		if n != "world/fmcp/init.lua" && n != "world/control.lua" {
			f, _ := w.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Store})
			f.Write([]byte(b))
		}
	}
	w.Close()
	if st, err := Check(buf.Bytes()); err != nil || st != Current {
		t.Fatalf("rewritten save: %v %v", st, err)
	}
	// An older soft-mod: one file differs.
	stale := replaceEntry(t, inj, "world/fmcp/api.lua", "-- old\n")
	if st, err := Check(stale); err != nil || st != Outdated {
		t.Fatalf("stale save: %v %v", st, err)
	}
}

func replaceEntry(t *testing.T, save []byte, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for n, b := range entries(t, save) {
		if n == name {
			b = body
		}
		f, _ := w.Create(n)
		f.Write([]byte(b))
	}
	w.Close()
	return buf.Bytes()
}
