package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"image/png"
	"io"
	"os"
	"path"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const root = "../.."

func TestModZip(t *testing.T) {
	v, err := Version(root)
	if err != nil {
		t.Fatal(err)
	}
	name, data, err := ModZip(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := "factorio-ai-assistant_" + v + ".zip"; name != want {
		t.Errorf("name %q, want %q: the portal and the game require this pattern", name, want)
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range r.File {
		dir, rest, _ := strings.Cut(f.Name, "/")
		if dir+".zip" != name {
			t.Errorf("%s is outside the mod's folder", f.Name)
		}
		if ext := path.Ext(rest); ext == ".go" || ext == ".exe" || ext == "" && rest != "LICENSE" {
			t.Errorf("%s does not belong in the mod", f.Name)
		}
		got[rest] = true
	}
	for _, want := range []string{"info.json", "control.lua", "changelog.txt", "thumbnail.png", "README.md", "LICENSE", "fmcp/init.lua", "fmcp/api.lua"} {
		if !got[want] {
			t.Errorf("the mod zip lacks %s", want)
		}
	}
}

func TestThumbnailSize(t *testing.T) {
	f, err := os.Open(root + "/" + modDir + "/thumbnail.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil || c.Width != 144 || c.Height != 144 {
		t.Fatalf("thumbnail is %dx%d (%v), want 144x144", c.Width, c.Height, err)
	}
}

// The game drops a changelog that breaks its format without saying so.
func TestChangelogFormat(t *testing.T) {
	b, err := os.ReadFile(root + "/" + modDir + "/changelog.txt")
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`^(-{99}|Version: \d+\.\d+\.\d+|Date: \S.*|  [^\s-][^:]*:|    - \S.*|      \S.*|)$`)
	seen := map[string]bool{}
	prev := ""
	for i, l := range strings.Split(string(b), "\n") {
		if !line.MatchString(l) || strings.HasSuffix(l, " ") || strings.Contains(l, "\t") {
			t.Errorf("line %d breaks the format: %q", i+1, l)
		}
		if strings.HasPrefix(l, "---") != strings.HasPrefix(l, strings.Repeat("-", 99)) {
			t.Errorf("line %d: a separator is exactly 99 dashes", i+1)
		}
		if strings.HasPrefix(prev, "---") != strings.HasPrefix(l, "Version: ") {
			t.Errorf("line %d: a version line must follow each separator", i+1)
		}
		if strings.HasPrefix(l, "Version: ") {
			if seen[l] {
				t.Errorf("line %d: duplicate %s", i+1, l)
			}
			seen[l] = true
		}
		prev = l
	}
}

func TestBundle(t *testing.T) {
	platform := runtime.GOOS + "/" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		t.Skip("reads a tar.gz")
	}
	name, data, err := Bundle(root, platform)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(gz)
	modes := map[string]int64{}
	var third []byte
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		dir, rest, _ := strings.Cut(h.Name, "/")
		if dir+".tar.gz" != name {
			t.Errorf("%s is outside the archive's folder", h.Name)
		}
		modes[rest] = h.Mode
		if rest == "THIRD-PARTY-LICENSES.txt" {
			if third, err = io.ReadAll(r); err != nil {
				t.Fatal(err)
			}
		}
	}
	for want, mode := range map[string]int64{
		"factorio-mcp": 0o755, "fmcp-softmod": 0o755, "start-bot.sh": 0o755,
		"GETTING-STARTED.md": 0o644, "docs/configuration.md": 0o644, "LICENSE": 0o644,
		"bot/.mcp.json": 0o644, "bot/.claude/settings.json": 0o644, "bot/bot-prompt.md": 0o644, "bot/bot.env.example": 0o644,
	} {
		if modes[want] != mode {
			t.Errorf("%s: mode %o, want %o", want, modes[want], mode)
		}
	}
	for _, want := range []string{"Go\n==", "github.com/modelcontextprotocol/go-sdk"} {
		if !strings.Contains(string(third), want) {
			t.Errorf("third-party licences lack %q", want)
		}
	}
}

func TestNotes(t *testing.T) {
	n, err := Notes(root)
	if err != nil || !strings.HasPrefix(n, "### ") || !strings.Contains(n, "\n- ") {
		t.Fatalf("%v: %q", err, n)
	}
}
