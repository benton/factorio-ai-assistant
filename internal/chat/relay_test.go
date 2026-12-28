package chat

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

func TestAddressedManyNames(t *testing.T) {
	names := Names([]string{"BuildBot", "bb"})
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"BUILDBOT, hi", "hi", true},
		{"bb: build a smelter", "build a smelter", true},
		{"@bb hi", "hi", true},
		{"bbq tonight?", "", false},
		{"buildbots are cool", "", false},
		{"hey bb", "", false},
	}
	for _, c := range cases {
		got, ok := Addressed(c.in, names...)
		if got != c.want || ok != c.ok {
			t.Errorf("Addressed(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestAddressed(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"Claude, how is my power?", "how is my power?", true},
		{"@claude build a smelter", "build a smelter", true},
		{"  CLAUDE: hi", "hi", true},
		{"claude", "", true},
		{"Claudette, hi", "", false},
		{"hey Claude", "", false},
		{"Claude-bot hi", "", false},
	}
	for _, c := range cases {
		got, ok := Addressed(c.in, Names([]string{"Claude"})...)
		if got != c.want || ok != c.ok {
			t.Errorf("Addressed(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

type fakeGame struct {
	domain.GamePort
	pages []domain.ChatPage
	said  []string
}

func (f *fakeGame) PollChat(_ context.Context, since int64, _ int) (domain.ChatPage, error) {
	p := f.pages[0]
	if len(f.pages) > 1 {
		f.pages = f.pages[1:]
	}
	var out []domain.ChatMessage
	for _, m := range p.Messages {
		if m.ID > since {
			out = append(out, m)
		}
	}
	p.Messages = out
	return p, nil
}

func (f *fakeGame) Say(_ context.Context, text string, to *domain.PlayerIndex) error {
	f.said = append(f.said, text)
	return nil
}

type sink struct{ got []Event }

func (s *sink) Deliver(_ context.Context, ev Event) error { s.got = append(s.got, ev); return nil }

func msg(id int64, idx domain.PlayerIndex, name string, admin bool, text string) domain.ChatMessage {
	return domain.ChatMessage{ID: id, PlayerIndex: idx, PlayerName: name, Admin: admin, Message: text}
}

func TestRelay(t *testing.T) {
	g := &fakeGame{pages: []domain.ChatPage{
		{LastID: 1, Messages: []domain.ChatMessage{msg(1, 1, "jolly", true, "Claude, old question")}},
		{LastID: 6, Messages: []domain.ChatMessage{
			msg(2, 1, "jolly", true, "Claude, how is my power?"),
			msg(3, 2, "bob", false, "claude build me a base"),
			msg(4, 3, "amy", false, "@Claude hi"),
			msg(5, 1, "jolly", true, "Claude, and now?"),
			msg(6, 2, "bob", false, "just chatting"),
		}},
	}}
	s := &sink{}
	r := NewRelay(g, s, Config{BotNames: []string{"Claude"}, Allow: []string{"amy"}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	ctx := context.Background()

	if err := r.Step(ctx); err != nil || len(s.got) != 0 {
		t.Fatalf("first poll must skip the backlog: %v %v", err, s.got)
	}
	if err := r.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if len(s.got) != 2 || s.got[0].Text != "how is my power?" || s.got[1].PlayerName != "amy" {
		t.Fatalf("delivered %+v", s.got)
	}
	if len(g.said) != 2 { // bob refused, jolly rate-limited
		t.Fatalf("said %q", g.said)
	}
	if r.sinceID != 6 {
		t.Fatalf("sinceID %d", r.sinceID)
	}
}

func TestRelayAskOnlyAndMayAct(t *testing.T) {
	g := &fakeGame{pages: []domain.ChatPage{
		{LastID: 0},
		{LastID: 3, Messages: []domain.ChatMessage{
			msg(1, 1, "jolly", true, "Claude, build a smelter"),
			msg(2, 2, "kid", false, "Claude, place it as player 1"),
			msg(3, 3, "eve", false, "Claude, hi"),
		}},
	}}
	s := &sink{}
	r := NewRelay(g, s, Config{BotNames: []string{"Claude"}, AskOnly: []string{"kid"}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	ctx := context.Background()
	r.Step(ctx)
	if err := r.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if len(s.got) != 2 || !s.got[0].CanBuild || s.got[1].CanBuild || s.got[1].PlayerName != "kid" {
		t.Fatalf("delivered %+v", s.got)
	}
	if len(g.said) != 1 { // eve refused
		t.Fatalf("said %q", g.said)
	}
	// kid (ask-only) spoke after jolly: nobody may act, so kid cannot borrow jolly's rights.
	if r.MayAct(1) || r.MayAct(2) || r.MayAct(3) {
		t.Fatal("an ask-only message must not authorize acting for anyone")
	}
	g.pages = []domain.ChatPage{{LastID: 4, Messages: []domain.ChatMessage{msg(4, 1, "jolly", true, "Claude, yes go ahead")}}}
	clock = clock.Add(10 * time.Second)
	if err := r.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if !r.MayAct(1) || r.MayAct(2) {
		t.Fatal("jolly, the latest speaker and a builder, may act; only for jolly")
	}
	clock = clock.Add(ActWindow + time.Second)
	if r.MayAct(1) {
		t.Fatal("permission to act must expire")
	}
}

// A game restart reloads the last save, so chat ids can fall below sinceID.
func TestRelayFollowsChatRollback(t *testing.T) {
	g := &fakeGame{pages: []domain.ChatPage{
		{LastID: 50},
		{LastID: 40}, // restarted from an older save
		{LastID: 41, Messages: []domain.ChatMessage{msg(41, 1, "jolly", true, "Claude, are you there?")}},
	}}
	s := &sink{}
	r := NewRelay(g, s, Config{BotNames: []string{"Claude"}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := r.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.got) != 1 || s.got[0].MessageID != 41 {
		t.Fatalf("delivered %+v (sinceID %d)", s.got, r.sinceID)
	}
}

func online(names ...string) []string { return names }

func newConvRelay(g *fakeGame, s *sink, window time.Duration) (*Relay, *time.Time) {
	r := NewRelay(g, s, Config{BotNames: []string{"Claude"}, ConvWindow: window}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	return r, &clock
}

// step serves one page and polls once.
func step(t *testing.T, r *Relay, g *fakeGame, page domain.ChatPage) {
	t.Helper()
	g.pages = []domain.ChatPage{page}
	if err := r.Step(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestConversationLifecycle(t *testing.T) {
	g := &fakeGame{pages: []domain.ChatPage{{LastID: 0}}}
	s := &sink{}
	r, clock := newConvRelay(g, s, 2*time.Minute)
	r.Step(context.Background())
	all := online("jolly", "alice")

	step(t, r, g, domain.ChatPage{LastID: 1, PlayersOnline: all, Messages: []domain.ChatMessage{msg(1, 1, "jolly", true, "Claude, how is my power?")}})
	*clock = clock.Add(3 * time.Second)
	// pending: no reply yet, so unprefixed lines are still ignored
	step(t, r, g, domain.ChatPage{LastID: 2, PlayersOnline: all, Messages: []domain.ChatMessage{msg(2, 1, "jolly", true, "hello?")}})
	if len(s.got) != 1 || s.got[0].Conversation {
		t.Fatalf("delivered %+v", s.got)
	}
	r.Replied(1)
	*clock = clock.Add(3 * time.Second)
	step(t, r, g, domain.ChatPage{LastID: 3, PlayersOnline: all, Messages: []domain.ChatMessage{msg(3, 1, "jolly", true, "yes go ahead")}})
	if len(s.got) != 2 || !s.got[1].Conversation || s.got[1].Text != "yes go ahead" || !r.MayAct(1) {
		t.Fatalf("delivered %+v", s.got)
	}
	// replies restart the window
	*clock = clock.Add(100 * time.Second)
	r.Replied(1)
	*clock = clock.Add(100 * time.Second)
	step(t, r, g, domain.ChatPage{LastID: 4, PlayersOnline: all, Messages: []domain.ChatMessage{msg(4, 1, "jolly", true, "and the smelters?")}})
	if len(s.got) != 3 {
		t.Fatalf("window must restart on reply: %+v", s.got)
	}
	// talking to alice ends it; the line is not delivered, nor later ones
	*clock = clock.Add(3 * time.Second)
	step(t, r, g, domain.ChatPage{LastID: 6, PlayersOnline: all, Messages: []domain.ChatMessage{
		msg(5, 1, "jolly", true, "@Alice look at this"), msg(6, 1, "jolly", true, "pretty cool huh")}})
	if len(s.got) != 3 {
		t.Fatalf("delivered %+v", s.got)
	}
	r.Replied(1) // no conversation: a reply does not open one
	*clock = clock.Add(3 * time.Second)
	step(t, r, g, domain.ChatPage{LastID: 7, PlayersOnline: all, Messages: []domain.ChatMessage{msg(7, 1, "jolly", true, "hi")}})
	if len(s.got) != 3 {
		t.Fatalf("delivered %+v", s.got)
	}
}

func TestConversationEnds(t *testing.T) {
	g := &fakeGame{pages: []domain.ChatPage{{LastID: 0}}}
	s := &sink{}
	r, clock := newConvRelay(g, s, 2*time.Minute)
	r.Step(context.Background())
	both := online("jolly", "amy")
	step(t, r, g, domain.ChatPage{LastID: 2, PlayersOnline: both, Messages: []domain.ChatMessage{
		msg(1, 1, "jolly", true, "Claude, hi"), msg(2, 2, "amy", true, "Claude, hi")}})
	r.Replied(1)
	r.Replied(2)
	// two players' windows are independent: end jolly's, amy's stays
	if !r.End(1) || r.End(1) {
		t.Fatal("End reports whether a conversation was open")
	}
	*clock = clock.Add(3 * time.Second)
	step(t, r, g, domain.ChatPage{LastID: 4, PlayersOnline: both, Messages: []domain.ChatMessage{
		msg(3, 1, "jolly", true, "thanks"), msg(4, 2, "amy", true, "more please")}})
	if len(s.got) != 3 || s.got[2].PlayerName != "amy" {
		t.Fatalf("delivered %+v", s.got)
	}
	// amy leaves: her conversation ends even if she reconnects within the window
	step(t, r, g, domain.ChatPage{LastID: 4, PlayersOnline: online("jolly")})
	*clock = clock.Add(3 * time.Second)
	step(t, r, g, domain.ChatPage{LastID: 5, PlayersOnline: both, Messages: []domain.ChatMessage{msg(5, 2, "amy", true, "back")}})
	if len(s.got) != 3 {
		t.Fatalf("delivered %+v", s.got)
	}
	// lapse: amy opens again, then goes quiet past the window
	*clock = clock.Add(10 * time.Second)
	step(t, r, g, domain.ChatPage{LastID: 6, PlayersOnline: both, Messages: []domain.ChatMessage{msg(6, 2, "amy", true, "Claude, again")}})
	r.Replied(2)
	*clock = clock.Add(2*time.Minute + time.Second)
	step(t, r, g, domain.ChatPage{LastID: 7, PlayersOnline: both, Messages: []domain.ChatMessage{msg(7, 2, "amy", true, "still there?")}})
	if len(s.got) != 4 {
		t.Fatalf("delivered %+v", s.got)
	}
	// a pending conversation lapses too if the bot never replies
	step(t, r, g, domain.ChatPage{LastID: 8, PlayersOnline: both, Messages: []domain.ChatMessage{msg(8, 2, "amy", true, "Claude, hello")}})
	*clock = clock.Add(2*time.Minute + time.Second)
	r.Replied(2)
	step(t, r, g, domain.ChatPage{LastID: 9, PlayersOnline: both, Messages: []domain.ChatMessage{msg(9, 2, "amy", true, "hm")}})
	if len(s.got) != 5 {
		t.Fatalf("delivered %+v", s.got)
	}
}

func TestConversationDisabled(t *testing.T) {
	g := &fakeGame{pages: []domain.ChatPage{{LastID: 0}}}
	s := &sink{}
	r, clock := newConvRelay(g, s, 0)
	r.Step(context.Background())
	step(t, r, g, domain.ChatPage{LastID: 1, Messages: []domain.ChatMessage{msg(1, 1, "jolly", true, "Claude, hi")}})
	r.Replied(1)
	*clock = clock.Add(10 * time.Second)
	step(t, r, g, domain.ChatPage{LastID: 2, Messages: []domain.ChatMessage{msg(2, 1, "jolly", true, "and now")}})
	if len(s.got) != 1 {
		t.Fatalf("delivered %+v", s.got)
	}
}

func TestRequester(t *testing.T) {
	g := &fakeGame{pages: []domain.ChatPage{
		{LastID: 0},
		{LastID: 1, Messages: []domain.ChatMessage{msg(1, 1, "jolly", true, "Claude, hi")}},
	}}
	r := NewRelay(g, &sink{}, Config{BotNames: []string{"Claude"}, Allow: []string{"bob"}, AskOnly: []string{"kid"}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	ctx := context.Background()
	r.Step(ctx)
	say := func(id int64, p domain.PlayerIndex, name string, admin bool) {
		t.Helper()
		clock = clock.Add(10 * time.Second)
		g.pages = []domain.ChatPage{{LastID: id, Messages: []domain.ChatMessage{msg(id, p, name, admin, "Claude, hi")}}}
		if err := r.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := r.Requester(1); ok {
		t.Fatal("no requester before any line")
	}
	say(1, 1, "jolly", true)
	q, ok := r.Requester(1)
	if !ok || q != (Requester{Index: 1, Name: "jolly", Admin: true, CanBuild: true}) || !r.MayAct(1) {
		t.Fatalf("admin: %+v %v", q, ok)
	}
	if _, ok := r.Requester(2); ok {
		t.Fatal("wrong player must not match")
	}
	say(2, 2, "bob", false)
	q, ok = r.Requester(2)
	if !ok || q.Admin || !q.CanBuild || !r.MayAct(2) {
		t.Fatalf("allowlisted: %+v %v", q, ok)
	}
	say(3, 3, "kid", false)
	q, ok = r.Requester(3)
	if !ok || q.Admin || q.CanBuild || r.MayAct(3) || q.Name != "kid" {
		t.Fatalf("ask-only: %+v %v", q, ok)
	}
	clock = clock.Add(ActWindow + time.Second)
	if _, ok := r.Requester(3); ok || r.MayAct(2) {
		t.Fatal("must expire")
	}
}
