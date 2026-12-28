package factoriomcp

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

// The soft-mod has no info.json, so fmcp/version.lua carries the version; it must match.
func TestBridgeVersionMatchesInfoJSON(t *testing.T) {
	b, err := os.ReadFile("info.json")
	if err != nil {
		t.Fatal(err)
	}
	var info struct{ Version string }
	if err := json.Unmarshal(b, &info); err != nil {
		t.Fatal(err)
	}
	lua, err := Lib.ReadFile("fmcp/version.lua")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`BRIDGE_VERSION = "([^"]+)"`).FindSubmatch(lua)
	if m == nil || string(m[1]) != info.Version {
		t.Fatalf("version.lua BRIDGE_VERSION %q, info.json %q", m, info.Version)
	}
}
