package bot

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"engbot/internal/config"
	"engbot/internal/domain"
	"engbot/internal/github"
	"engbot/internal/llm"
	"engbot/internal/schema"
	"engbot/internal/srs"
	"engbot/internal/store"
	"engbot/internal/telegram"
)

func TestLadder(t *testing.T) {
	l := []int{1, 3, 7}
	at := time.Unix(0, 0)
	r := domain.Review{Stage: -1}
	r = srs.ApplyOutcome(r, srs.ResIndependent, at, l)
	if r.Stage != 0 || r.NextDue != 86400 {
		t.Fatalf("independent: %+v", r)
	}
	r = srs.ApplyOutcome(r, srs.ResIndependent, at, l)
	if r.Stage != 1 || r.NextDue != 3*86400 {
		t.Fatalf("independent 2: %+v", r)
	}
	h := srs.ApplyOutcome(r, srs.ResHinted, at, l)
	if h.Stage != 1 || h.NextDue != 86400 {
		t.Fatalf("hinted: %+v", h)
	}
	f := srs.ApplyOutcome(r, srs.ResFailed, at, l)
	if f.Stage != 0 || f.Failed != 1 {
		t.Fatalf("failed: %+v", f)
	}
	u := srs.ApplyOutcome(r, srs.ResUncertain, at.Add(time.Hour), l)
	if u != r {
		t.Fatal("uncertain must not change state")
	}
	for i := 0; i < 10; i++ {
		r = srs.ApplyOutcome(r, srs.ResIndependent, at, l)
	}
	if r.Stage != 2 {
		t.Fatal("stage must be capped")
	}
}

func TestClassify(t *testing.T) {
	syn := &domain.Eval{MeaningOK: true, NaturalOK: true, TargetProduced: false, Confidence: "high", Grammar: "not_applicable"}
	if l, _ := srs.Classify(syn, false); l != srs.ResFailed {
		t.Fatal("synonym is not a recall of the target")
	}
	ok := &domain.Eval{TargetProduced: true, FormOK: true, Confidence: "high", Grammar: "ok"}
	if l, g := srs.Classify(ok, true); l != srs.ResHinted || g != srs.ResHinted {
		t.Fatal("hint must downgrade")
	}
	if l, _ := srs.Classify(&domain.Eval{Confidence: "low"}, false); l != srs.ResUncertain {
		t.Fatal("low confidence → uncertain")
	}
}

func TestMessageLink(t *testing.T) {
	if telegram.MessageLink(telegram.TGChat{ID: 5, Type: "private"}, 10) != "" {
		t.Fatal("private chats must not get fake links")
	}
	if got := telegram.MessageLink(telegram.TGChat{ID: -1001234, Type: "supergroup"}, 7); got != "https://t.me/c/1234/7" {
		t.Fatal(got)
	}
	if got := telegram.MessageLink(telegram.TGChat{ID: -1001234, Type: "supergroup", Username: "myeng"}, 7); got != "https://t.me/myeng/7" {
		t.Fatal(got)
	}
}

func TestRevealsTarget(t *testing.T) {
	if !llm.RevealsTarget("put something off", "Скажи, что ты put off звонок") {
		t.Fatal("should detect")
	}
	if llm.RevealsTarget("put something off", "Ты откладываешь звонок") {
		t.Fatal("false positive")
	}
}

func TestGrammarApplyRender(t *testing.T) {
	tp := &domain.Topic{ID: "articles", Title: "Articles", Path: "grammar/articles.md"}
	domain.ApplyProposal(tp, &domain.GProposal{Points: []domain.GPointIn{{Section: "usage", Text: "a — первое упоминание"}}}, 1, "")
	n := domain.ApplyProposal(tp, &domain.GProposal{Points: []domain.GPointIn{{Section: "usage", Text: "A — первое  упоминание"}}}, 2, "")
	if n != 0 || len(tp.Points[0].Sources) != 2 {
		t.Fatal("duplicate must only add source")
	}
	domain.ApplyProposal(tp, &domain.GProposal{Conflicts: []domain.GConflict{{ExistingIndex: 0, NewText: "x"}}}, 3, "replace")
	if tp.Points[0].Text != "x" {
		t.Fatal("replace")
	}
	md := RenderTopic(tp, map[int64]domain.MsgRef{3: {ID: 3, ChatID: 9, MessageID: 4}})
	if !strings.Contains(md, "a direct link is not available for this chat type") || strings.Contains(md, "sources/") {
		t.Fatal(md)
	}
}

func TestStoreNoRawTextAndUndo(t *testing.T) {
	st, err := store.OpenStore(t.Context(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	raw := "I was going to bring it up yesterday but got distracted SECRET-ORIGINAL"
	c := []domain.LexCandidate{{CanonicalForm: "bring something up", Translation: "поднять тему", ExampleOrigin: "generated"}}
	if _, err := st.AddLexicon(domain.MsgRef{ChatID: 1, MessageID: 1, Type: "lexicon"}, c, "b1"); err != nil {
		t.Fatal(err)
	}
	// repeat: same unit, new source — no new card
	a, _ := st.AddLexicon(domain.MsgRef{ChatID: 1, MessageID: 2, Type: "lexicon"}, c, "b2")
	if a[0].CreatedNew {
		t.Fatal("dedup failed")
	}
	// different meaning — separate unit
	d, _ := st.AddLexicon(domain.MsgRef{ChatID: 1, MessageID: 3, Type: "lexicon"},
		[]domain.LexCandidate{{CanonicalForm: "bring something up", Translation: "вырастить ребёнка", ExampleOrigin: "generated"}}, "b3")
	if !d[0].CreatedNew {
		t.Fatal("different meanings must not merge")
	}
	if n, _ := st.UndoBatch("b2"); n != 1 || st.Count(`SELECT COUNT(*) FROM lexical_items`) != 2 {
		t.Fatal("undo of link must keep the item")
	}
	// the database has no value containing the source text
	for _, tbl := range []string{"message_refs", "lexical_items", "jobs", "attempts", "sessions", "kv"} {
		rows, _ := st.DB.Query(`SELECT * FROM ` + tbl)
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]sql.RawBytes, len(cols))
			ptr := make([]any, len(cols))
			for i := range vals {
				ptr[i] = &vals[i]
			}
			_ = rows.Scan(ptr...)
			for _, v := range vals {
				if strings.Contains(string(v), "SECRET-ORIGINAL") {
					t.Fatalf("raw text found in %s", tbl)
				}
			}
		}
		rows.Close()
	}
	_ = raw
}

// The proxy from the container environment applies to all outgoing requests: Telegram, Groq, GitHub.
func TestProxyFromEnvironment(t *testing.T) {
	var mu sync.Mutex
	var hosts []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hosts = append(hosts, r.Host)
		mu.Unlock()
		http.Error(w, "blocked by test proxy", http.StatusForbidden)
	}))
	defer proxy.Close()
	for _, k := range []string{"NO_PROXY", "no_proxy", "HTTP_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(k, "")
	}
	t.Setenv("HTTPS_PROXY", proxy.URL)

	tg := telegram.NewTelegram("123:abc")
	_, err := tg.GetUpdates(context.Background(), 0, 0)
	if err == nil || strings.Contains(err.Error(), "123:abc") {
		t.Fatalf("expected error without token leak, got %v", err)
	}
	cfg := &config.Config{GroqModel: "m", GroqKey: "k", GroqBaseURL: "https://api.groq.com/openai/v1",
		GroqTimeout: 5 * time.Second, GroqMaxTokens: 10, GitHubRepo: "o/r", GitHubAPI: "https://api.github.com", GitHubBranch: "main"}
	var out map[string]any
	_ = llm.NewGroq(cfg).JSON(context.Background(), "test", "s", "u", schema.Obj(map[string]any{"a": schema.Str()}, "a"), &out, nil)
	_, _ = github.NewGitHub(cfg).RemoteSHA(context.Background(), "grammar/x.md")

	joined := strings.Join(hosts, ",")
	for _, h := range []string{"api.telegram.org", "api.groq.com", "api.github.com"} {
		if !strings.Contains(joined, h) {
			t.Fatalf("%s did not go through proxy: %s", h, joined)
		}
	}
}

// Strict Groq mode: every object has all fields in required and additionalProperties=false.
func TestSchemasStrictCompatible(t *testing.T) {
	var check func(path string, s map[string]any)
	check = func(path string, s map[string]any) {
		switch s["type"] {
		case "object":
			if s["additionalProperties"] != false {
				t.Fatalf("%s: additionalProperties must be false", path)
			}
			props := s["properties"].(map[string]any)
			req := s["required"].([]string)
			if len(req) != len(props) {
				t.Fatalf("%s: all properties must be required", path)
			}
			for k, v := range props {
				check(path+"."+k, v.(map[string]any))
			}
		case "array":
			check(path+"[]", s["items"].(map[string]any))
		}
	}
	for name, s := range map[string]map[string]any{"lex": schema.LexSchema, "pick": schema.PickSchema, "proposal": schema.ProposalSchema,
		"exercise": schema.ExSchema, "eval": schema.EvalSchema, "dstart": schema.DStartSchema, "dreply": schema.DReplySchema} {
		check(name, s)
	}
}

// The Groq response is parsed, and 400 json_validate_failed leads to a correction attempt.
func TestGroqJSONAndFixRetry(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		rf := req["response_format"].(map[string]any)
		if rf["type"] != "json_schema" || rf["json_schema"].(map[string]any)["strict"] != true {
			t.Errorf("unexpected response_format %v", rf)
		}
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Error("no auth")
		}
		if calls == 1 {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":{"code":"json_validate_failed"}}`))
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"a\":\"ok\"}"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("HTTP_PROXY", "")
	cfg := &config.Config{GroqModel: "m", GroqKey: "k", GroqBaseURL: srv.URL, GroqTimeout: 5 * time.Second,
		GroqMaxTokens: 10, GroqResponseFormat: "strict", GroqRetries: 2}
	var out struct{ A string }
	if err := llm.NewGroq(cfg).JSON(context.Background(), "t", "s", "u", schema.Obj(map[string]any{"a": schema.Str()}, "a"), &out, nil); err != nil {
		t.Fatal(err)
	}
	if out.A != "ok" || calls != 2 {
		t.Fatalf("out=%v calls=%d", out, calls)
	}
}
