// Package chat relays in-game chat addressed to the bot into an MCP session.
// It polls the mod, keeps only lines that address the bot by name from
// admins or allowlisted players, rate-limits each player, and hands the rest
// to a Sink (Claude Code channel notifications in production).
//
// Once the bot replies to a player who addressed it, that player is in a
// conversation: for Config.ConvWindow after each reply their lines reach the
// bot without the name prefix, until they address another connected player,
// leave, or the bot calls End.
package chat

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

// Event is a chat line addressed to the bot, with the address stripped.
type Event struct {
	MessageID   int64
	PlayerIndex domain.PlayerIndex
	PlayerName  string
	Text        string
	// CanBuild: admin or FACTORIO_PLACE_ALLOW, so the bot may place and deconstruct for them.
	CanBuild bool
	// Admin: the author is an in-game admin.
	Admin bool
	// Conversation: the player is in a conversation with the bot, so the line
	// may not carry the bot's name.
	Conversation bool
}

// ActWindow is how long after addressing the bot a builder may have it act for them.
const ActWindow = 15 * time.Minute

// Sink receives addressed chat lines.
type Sink interface {
	Deliver(ctx context.Context, ev Event) error
}

type Config struct {
	// BotNames are the names players address the bot by (case-insensitive).
	BotNames []string
	Poll     time.Duration
	// Allow names non-admin players who may address the bot and have it build.
	Allow []string
	// AskOnly names players who may address the bot but not have it build.
	AskOnly []string
	// MinGap is the shortest time between two lines from one player.
	MinGap time.Duration
	// ConvWindow is how long a conversation stays open after the bot's latest
	// reply to the player; 0 disables conversations.
	ConvWindow time.Duration
	// ConvGap is MinGap for players in a conversation.
	ConvGap time.Duration
}

// conv is one player's conversation: pending until the bot first replies, then open.
type conv struct {
	name    string
	open    bool
	expires time.Time
}

type Relay struct {
	game domain.GamePort
	sink Sink
	cfg  Config
	log  *slog.Logger
	now  func() time.Time

	started bool
	sinceID int64
	last    map[domain.PlayerIndex]time.Time // last delivered line
	warned  map[domain.PlayerIndex]time.Time // last refusal sent

	mu     sync.Mutex
	latest Event     // most recent line delivered to the bot
	at     time.Time // when it was delivered
	convs  map[domain.PlayerIndex]*conv
}

func NewRelay(game domain.GamePort, sink Sink, cfg Config, log *slog.Logger) *Relay {
	if cfg.Poll <= 0 {
		cfg.Poll = time.Second
	}
	cfg.BotNames = Names(cfg.BotNames)
	if cfg.MinGap <= 0 {
		cfg.MinGap = 5 * time.Second
	}
	if cfg.ConvGap <= 0 {
		cfg.ConvGap = 2 * time.Second
	}
	return &Relay{game: game, sink: sink, cfg: cfg, log: log, now: time.Now,
		last: map[domain.PlayerIndex]time.Time{}, warned: map[domain.PlayerIndex]time.Time{},
		convs: map[domain.PlayerIndex]*conv{}}
}

// Run polls until ctx ends. Errors are logged and polling continues.
func (r *Relay) Run(ctx context.Context) {
	t := time.NewTicker(r.cfg.Poll)
	defer t.Stop()
	for {
		if err := r.Step(ctx); err != nil && ctx.Err() == nil {
			r.log.Warn("chat poll failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Step polls once. The first successful poll only records where chat is, so
// lines typed before the server started are not answered.
func (r *Relay) Step(ctx context.Context) error {
	page, err := r.game.PollChat(ctx, r.sinceID, 0)
	if err != nil {
		return err
	}
	if !r.started {
		r.started, r.sinceID = true, page.LastID
		return nil
	}
	if page.LastID < r.sinceID {
		// The game restarted from an older save and its chat ids rolled back.
		r.log.Info("chat ids rolled back; following the game", "from", r.sinceID, "to", page.LastID)
		r.sinceID = page.LastID
		return nil
	}
	r.sweep(page.PlayersOnline)
	for _, m := range page.Messages {
		r.sinceID = max(r.sinceID, m.ID)
		now := r.now()
		inConv := r.inConversation(m.PlayerIndex, now)
		text, ok := Addressed(m.Message, r.cfg.BotNames...)
		if !ok {
			if !inConv {
				continue
			}
			if r.addressesOther(m, page.PlayersOnline) {
				r.End(m.PlayerIndex)
				r.log.Info("conversation ended: player addressed someone else", "player", m.PlayerName)
				continue
			}
			text = strings.TrimSpace(m.Message)
		}
		gap := r.cfg.MinGap
		if inConv {
			gap = r.cfg.ConvGap
		}
		canBuild := m.Admin || slices.Contains(r.cfg.Allow, m.PlayerName)
		switch {
		case !canBuild && !slices.Contains(r.cfg.AskOnly, m.PlayerName):
			r.refuse(ctx, m.PlayerIndex, now, "only admins and allowlisted players can ask me for things.")
		case now.Sub(r.last[m.PlayerIndex]) < gap:
			r.refuse(ctx, m.PlayerIndex, now, "one request at a time, please; try again in a few seconds.")
		case text == "":
			if ok {
				r.refuse(ctx, m.PlayerIndex, now, "yes? Ask me something after my name.")
			}
		default:
			r.last[m.PlayerIndex] = now
			ev := Event{MessageID: m.ID, PlayerIndex: m.PlayerIndex, PlayerName: m.PlayerName, Text: text,
				CanBuild: canBuild, Admin: m.Admin, Conversation: inConv}
			r.mu.Lock()
			r.latest, r.at = ev, now
			if _, open := r.convs[m.PlayerIndex]; !open && r.cfg.ConvWindow > 0 {
				r.convs[m.PlayerIndex] = &conv{name: m.PlayerName, expires: now.Add(r.cfg.ConvWindow)}
			}
			r.mu.Unlock()
			if err := r.sink.Deliver(ctx, ev); err != nil {
				return err
			}
		}
	}
	if page.LastID > r.sinceID {
		r.sinceID = page.LastID
	}
	return nil
}

// Requester describes the player whose chat line the bot is currently serving.
type Requester struct {
	Index    domain.PlayerIndex
	Name     string
	Admin    bool // in-game admin
	CanBuild bool // admin or FACTORIO_PLACE_ALLOW
}

// Requester returns the latest chat author if p is that author and the line
// arrived within ActWindow.
func (r *Relay) Requester(p domain.PlayerIndex) (Requester, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.at == (time.Time{}) || r.latest.PlayerIndex != p || r.now().Sub(r.at) > ActWindow {
		return Requester{}, false
	}
	return Requester{Index: p, Name: r.latest.PlayerName, Admin: r.latest.Admin, CanBuild: r.latest.CanBuild}, true
}

// MayAct reports whether p wrote the latest line delivered to the bot, has
// build rights, and wrote it within ActWindow. Building tools check it so no
// chat line can make the bot act for a player other than its author.
func (r *Relay) MayAct(p domain.PlayerIndex) bool {
	q, ok := r.Requester(p)
	return ok && q.CanBuild
}

// Replied records that the bot spoke privately to p: a pending conversation
// opens, an open one restarts its window. Players who have not addressed the
// bot are unaffected.
func (r *Relay) Replied(p domain.PlayerIndex) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.convs[p]
	now := r.now()
	if c == nil || now.After(c.expires) {
		delete(r.convs, p)
		return
	}
	c.open, c.expires = true, now.Add(r.cfg.ConvWindow)
}

// End closes p's conversation, pending or open; it reports whether there was one.
func (r *Relay) End(p domain.PlayerIndex) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.convs[p]
	delete(r.convs, p)
	return ok
}

// inConversation reports whether p has an open, unexpired conversation.
func (r *Relay) inConversation(p domain.PlayerIndex, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.convs[p]
	return c != nil && c.open && !now.After(c.expires)
}

// sweep drops lapsed conversations and those of players no longer online.
// An empty online list is ignored: an older mod does not send it.
func (r *Relay) sweep(online []string) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for p, c := range r.convs {
		gone := len(online) > 0 && !slices.Contains(online, c.name)
		if gone || now.After(c.expires) {
			delete(r.convs, p)
			r.log.Info("conversation ended", "player", c.name, "left", gone)
		}
	}
}

// addressesOther reports whether m starts with the name of another connected player.
func (r *Relay) addressesOther(m domain.ChatMessage, online []string) bool {
	others := slices.DeleteFunc(slices.Clone(online), func(n string) bool { return strings.EqualFold(n, m.PlayerName) })
	_, ok := Addressed(m.Message, Names(others)...)
	return ok && len(others) > 0
}

// refuse replies privately, at most once per MinGap per player.
func (r *Relay) refuse(ctx context.Context, p domain.PlayerIndex, now time.Time, text string) {
	if now.Sub(r.warned[p]) < r.cfg.MinGap {
		return
	}
	r.warned[p] = now
	if err := r.game.Say(ctx, text, &p); err != nil {
		r.log.Warn("chat refusal failed", "err", err)
	}
}

// Names lowercases bot names and orders them longest first, so a name that
// is a prefix of another ("bb", "bbot") never shadows it. Relay does this once.
func Names(names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n = strings.ToLower(strings.TrimSpace(n)); n != "" {
			out = append(out, n)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// Addressed reports whether msg starts with one of the bot's names ("BuildBot ...",
// "@bb ...", "buildbot, ..."), case-insensitively, and returns the rest.
// names must come from Names (lowercase, longest first).
func Addressed(msg string, names ...string) (string, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(msg), "@")
	for _, name := range names {
		if len(s) < len(name) || !strings.EqualFold(s[:len(name)], name) {
			continue
		}
		rest := s[len(name):]
		if rest != "" {
			r := []rune(rest)[0]
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
				continue // "bbq" is not "bb"
			}
		}
		return strings.TrimSpace(strings.TrimLeft(rest, ",:;!?. \t")), true
	}
	return "", false
}
