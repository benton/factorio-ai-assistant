package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bentonroberts.com/factorio/mcp/internal/chat"
	"bentonroberts.com/factorio/mcp/internal/domain"
)

// ChannelMethod is Claude Code's channel event notification (research preview).
const ChannelMethod = "notifications/claude/channel"

var errNotConnected = errors.New("channel: transport not connected")

// ChannelTransport wraps a transport so the server can push Claude Code channel
// events, which the SDK has no API for, as raw JSON-RPC notifications.
type ChannelTransport struct {
	Inner mcp.Transport

	mu   sync.Mutex
	conn mcp.Connection
}

func (t *ChannelTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	c, err := t.Inner.Connect(ctx)
	if err == nil {
		t.mu.Lock()
		t.conn = c
		t.mu.Unlock()
	}
	return c, err
}

type channelParams struct {
	Content string            `json:"content"`
	Meta    map[string]string `json:"meta"`
}

// Deliver implements chat.Sink. Meta keys must be [A-Za-z0-9_]+ or Claude Code drops them.
func (t *ChannelTransport) Deliver(ctx context.Context, ev chat.Event) error {
	t.mu.Lock()
	c := t.conn
	t.mu.Unlock()
	if c == nil {
		return errNotConnected
	}
	params, err := json.Marshal(channelParams{Content: SanitizeText(ev.Text), Meta: map[string]string{
		"player_index": strconv.Itoa(int(ev.PlayerIndex)),
		"player_name":  sanitizeName(ev.PlayerName, ev.PlayerIndex),
		"message_id":   strconv.FormatInt(ev.MessageID, 10),
		"can_build":    strconv.FormatBool(ev.CanBuild),
		"conversation": strconv.FormatBool(ev.Conversation),
	}})
	if err != nil {
		return err
	}
	return c.Write(ctx, &jsonrpc.Request{Method: ChannelMethod, Params: params})
}

// MaxTextRunes caps one chat line delivered to the session.
const MaxTextRunes = 500

// SanitizeText keeps a player's chat line from imitating the session's
// <channel> markup: control characters are dropped, angle brackets replaced
// by look-alike quotes, and the line capped at MaxTextRunes.
func SanitizeText(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == MaxTextRunes {
			b.WriteString("…")
			break
		}
		switch {
		case r == '<':
			r = '‹'
		case r == '>':
			r = '›'
		case unicode.IsControl(r):
			continue
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

var validName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// sanitizeName passes Factorio-legal player names through and replaces anything else.
func sanitizeName(name string, idx domain.PlayerIndex) string {
	if validName.MatchString(name) {
		return name
	}
	return "player" + strconv.Itoa(int(idx))
}
