package main

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bentonroberts.com/factorio/mcp/internal/chat"
	"bentonroberts.com/factorio/mcp/internal/domain"
	"bentonroberts.com/factorio/mcp/internal/fetch"
	"bentonroberts.com/factorio/mcp/internal/mcpserver"
	"bentonroberts.com/factorio/mcp/internal/memory"
)

// Variables factorio-mcp reads that the container deliberately does not pass.
var notInContainerEnv = map[string]bool{
	"FACTORIO_CHAT_POLL_MS": true, // tuning knob; the default is right for the container
}

// TestDeployPassesDocumentedVariables fails when a variable that factorio-mcp
// reads and docs/configuration.md documents is missing from the env block of
// deploy/claude/bot/.mcp.json, which would make it impossible to set in the container.
func TestDeployPassesDocumentedVariables(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	src := read("main.go")
	mcp := read("../../deploy/claude/bot/.mcp.json")
	var documented []string
	for _, line := range strings.Split(read("../../docs/configuration.md"), "\n") {
		if m := regexp.MustCompile("^\\| `(FACTORIO_[A-Z_]+)` \\|").FindStringSubmatch(line); m != nil {
			documented = append(documented, m[1])
		}
	}
	if len(documented) < 10 {
		t.Fatalf("found only %d documented variables; table format changed?", len(documented))
	}
	checked := 0
	for _, v := range documented {
		if !strings.Contains(src, `"`+v+`"`) || notInContainerEnv[v] {
			continue
		}
		checked++
		if !strings.Contains(mcp, `"`+v+`"`) {
			t.Errorf("%s is read by factorio-mcp but missing from deploy/claude/bot/.mcp.json", v)
		}
	}
	if checked == 0 {
		t.Fatal("checked nothing")
	}
}

type noConvs struct{}

func (noConvs) Replied(domain.PlayerIndex)  {}
func (noConvs) End(domain.PlayerIndex) bool { return true }

// TestBotPromptNamesEveryTool fails when a tool factorio-mcp can register is
// missing from the bot's system prompt, so the bot is told of every capability.
func TestBotPromptNamesEveryTool(t *testing.T) {
	b, err := os.ReadFile("../../deploy/claude/bot-prompt.md")
	if err != nil {
		t.Fatal(err)
	}
	prompt := string(b)
	f, err := fetch.New([]string{"example.com"}, 1024, nil)
	if err != nil {
		t.Fatal(err)
	}
	opts := mcpserver.Options{Channel: true, Conversations: noConvs{}, Memory: &memory.Store{}, Fetcher: f,
		Requester: func(domain.PlayerIndex) (chat.Requester, bool) { return chat.Requester{}, true }}
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := mcpserver.New(nil, opts).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) < 20 {
		t.Fatalf("only %d tools registered; options not all on?", len(res.Tools))
	}
	for _, tool := range res.Tools {
		// A list entry of its own: "- `name`: ...", not a mention in prose.
		if !regexp.MustCompile("(?m)^- `" + tool.Name + "`: ").MatchString(prompt) {
			t.Errorf("deploy/claude/bot-prompt.md has no list entry \"- `%s`: \"", tool.Name)
		}
	}
}
