package bot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"engbot/internal/config"
	"engbot/internal/domain"
	"engbot/internal/github"
	"engbot/internal/jsonx"
	"engbot/internal/llm"
	"engbot/internal/store"
	"engbot/internal/telegram"
)

type Bot struct {
	cfg    *config.Config
	tg     *telegram.Telegram
	llm    *llm.LLM
	st     *store.Store
	gh     *github.GitHub
	chatID int64
	live   *Live
	expl   map[int64]string // detailed breakdowns are kept only in memory
	wake   chan struct{}
}

func NewBot(cfg *config.Config, tg *telegram.Telegram, lm *llm.LLM, st *store.Store, gh *github.GitHub) *Bot {
	return &Bot{
		cfg:  cfg,
		tg:   tg,
		llm:  lm,
		st:   st,
		gh:   gh,
		expl: map[int64]string{},
		wake: make(chan struct{}, 1),
	}
}

func esc(s string) string { return html.EscapeString(s) }

var menu = map[string]any{
	"keyboard": [][]map[string]string{
		{{"text": "Train"}, {"text": "Progress"}},
		{{"text": "Grammar"}, {"text": "Finish"}},
	},
	"resize_keyboard": true, "is_persistent": true,
}

func (b *Bot) send(ctx context.Context, text string, markup any) {
	if err := b.tg.Send(ctx, b.chatID, text, markup); err != nil {
		log.Printf("tg send error: %v", err)
	}
}

func (b *Bot) Run(ctx context.Context) {
	if id, _ := strconv.ParseInt(b.st.KVGet("chat_id"), 10, 64); id != 0 {
		b.chatID = id
	} else {
		b.chatID = b.cfg.AllowedUserID // private chat: chat_id = user_id
	}
	if s, _ := b.st.ActiveSession(); s != nil {
		b.send(ctx, "There is an unfinished training. Continue?", telegram.Kb(telegram.Row(telegram.Button("Continue", "resume"), telegram.Button("Finish", "stop"))))
	}
	go b.worker(ctx)

	offset, _ := strconv.ParseInt(b.st.KVGet("offset"), 10, 64)
	for ctx.Err() == nil {
		ups, err := b.tg.GetUpdates(ctx, offset, 50)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("getUpdates: %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
		for _, u := range ups {
			b.safeHandle(ctx, u)
			offset = u.UpdateID + 1
			b.st.KVSet("offset", strconv.FormatInt(offset, 10))
		}
	}
}

func (b *Bot) safeHandle(ctx context.Context, u telegram.TGUpdate) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic in handler: %v", r)
		}
	}()
	hctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	if cq := u.CallbackQuery; cq != nil {
		if cq.From.ID != b.cfg.AllowedUserID {
			b.tg.Answer(hctx, cq.ID, "")
			return
		}
		if cq.Message != nil {
			b.setChat(cq.Message.Chat.ID)
		}
		b.tg.Answer(hctx, cq.ID, "")
		b.onCallback(hctx, cq)
		return
	}
	m := u.Message
	if m == nil || m.From == nil || m.From.ID != b.cfg.AllowedUserID {
		return // other people's messages are ignored
	}
	b.setChat(m.Chat.ID)
	b.onMessage(hctx, m)
}

func (b *Bot) setChat(id int64) {
	if id != b.chatID {
		b.chatID = id
		b.st.KVSet("chat_id", strconv.FormatInt(id, 10))
	}
}

var grammarTag = regexp.MustCompile(`(?i)(^|\s)#grammar\b`)

func (b *Bot) onMessage(ctx context.Context, m *telegram.TGMessage) {
	text := m.Text
	if text == "" {
		text = m.Caption
	}
	text = strings.TrimSpace(text)
	if text == "" {
		b.send(ctx, "I only understand text for now.", nil)
		return
	}
	ref := domain.MsgRef{ChatID: m.Chat.ID, MessageID: m.MessageID, URL: telegram.MessageLink(m.Chat, m.MessageID)}

	if strings.HasPrefix(text, "/") {
		cmd, arg, _ := strings.Cut(text, " ")
		cmd, _, _ = strings.Cut(cmd, "@")
		switch cmd {
		case "/start", "/help":
			b.help(ctx)
		case "/train":
			b.startTraining(ctx)
		case "/stop":
			b.stopTraining(ctx)
		case "/progress":
			b.progress(ctx)
		case "/grammar":
			b.grammarList(ctx)
		case "/add":
			arg = strings.TrimSpace(arg)
			if arg == "" {
				b.send(ctx, "Write the material after the command: <code>/add bring something up</code>", nil)
				return
			}
			ref.Type = "lexicon"
			b.addLexicon(ctx, arg, ref)
		default:
			b.send(ctx, "Unknown command. /help — list of commands.", nil)
		}
		return
	}
	switch text {
	case "Train":
		b.startTraining(ctx)
		return
	case "Progress":
		b.progress(ctx)
		return
	case "Grammar":
		b.grammarList(ctx)
		return
	case "Finish":
		b.stopTraining(ctx)
		return
	}
	if grammarTag.MatchString(text) {
		ref.Type = "grammar"
		b.addGrammar(ctx, strings.TrimSpace(grammarTag.ReplaceAllString(text, " ")), ref)
		return
	}
	if s, _ := b.st.ActiveSession(); s != nil {
		ref.Type = "answer"
		b.onAnswer(ctx, s, text, ref)
		return
	}
	ref.Type = "lexicon"
	b.addLexicon(ctx, text, ref)
}

func (b *Bot) help(ctx context.Context) {
	b.send(ctx, `<b>English conversational trainer</b>

• Just send a word, phrase, or text — I'll extract useful conversational expressions.
• Message with <code>#grammar</code> — grammar note, adds to the GitHub knowledge base.
• /train — short training (5 exercises + mini-dialogue).
• During training, plain text is an answer. Add lexicon: <code>/add …</code>, grammar: <code>#grammar</code>.
• /progress — progress, /grammar — learned topics, /stop — finish training.`, menu)
}

func newBatchID() string {
	var x [6]byte
	_, _ = rand.Read(x[:])
	return hex.EncodeToString(x[:])
}

func failText(err error) string {
	if errors.Is(err, llm.ErrQuota) {
		return "Groq request limit exceeded"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "model did not respond in time"
	}
	return "model unavailable or returned invalid response"
}

// ---------- lexicon ----------

func (b *Bot) addLexicon(ctx context.Context, text string, ref domain.MsgRef) {
	if b.st.RefExists(ref.ChatID, ref.MessageID) {
		b.send(ctx, "This message has already been processed.", nil)
		return
	}
	b.tg.Typing(ctx, b.chatID)
	res, err := b.llm.ExtractLexicon(ctx, text, b.cfg.MaxItems)
	if err != nil {
		b.send(ctx, "Failed to process: "+failText(err)+". Material <b>not saved</b> — send it again later.", nil)
		return
	}
	if len(res.Items) == 0 {
		b.send(ctx, "No useful conversational expressions found here. Nothing saved.", nil)
		return
	}
	batch := newBatchID()
	added, err := b.st.AddLexicon(ref, res.Items, batch)
	if err != nil {
		log.Printf("db add lexicon: %v", err)
		b.send(ctx, "Database error — material not saved, send it again.", nil)
		return
	}
	var forms []string
	known := 0
	for _, a := range added {
		forms = append(forms, "<b>"+esc(a.Item.CanonicalForm)+"</b>")
		if !a.CreatedNew {
			known++
		}
	}
	msg := fmt.Sprintf("Added %s:\n%s", plural(len(added), "expression", "expressions"), strings.Join(forms, " · "))
	if known > 0 {
		msg += fmt.Sprintf("\n\n%d already in dictionary — added source, learning history preserved.", known)
	}
	if res.MoreAvailable {
		msg += fmt.Sprintf("\n\nThere are more useful items in the text, but the limit is %d per message. Send the needed fragment separately.", b.cfg.MaxItems)
	}
	b.send(ctx, msg, telegram.Kb(telegram.Row(telegram.Button("View", "view:"+batch), telegram.Button("Cancel addition", "undo:"+batch))))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func refLabel(r domain.MsgRef) string {
	if r.URL != "" {
		return fmt.Sprintf(`<a href="%s">message</a>`, esc(r.URL))
	}
	return "direct link not available for this chat type"
}

func (b *Bot) viewBatch(ctx context.Context, batch string) {
	items := b.st.BatchItems(batch)
	if len(items) == 0 {
		b.send(ctx, "This addition has already been cancelled or not found.", nil)
		return
	}
	var sb strings.Builder
	for _, it := range items {
		fmt.Fprintf(&sb, "<b>%s</b> — %s\n", esc(it.CanonicalForm), esc(it.Translation))
		if it.UsageNote != "" {
			fmt.Fprintf(&sb, "<i>%s</i>\n", esc(it.UsageNote))
		}
		if it.Example != "" {
			origin := "from your material"
			if it.ExampleOrigin == "generated" {
				origin = "example composed by the model"
			}
			fmt.Fprintf(&sb, "› %s (%s)\n", esc(it.Example), origin)
		}
		if it.Ambiguous {
			sb.WriteString("⚠ meaning ambiguous by context\n")
		}
		var src []string
		for _, r := range b.st.ItemSources(it.ID) {
			src = append(src, refLabel(r))
		}
		fmt.Fprintf(&sb, "Source: %s\n\n", strings.Join(src, ", "))
	}
	b.send(ctx, sb.String(), nil)
}

// ---------- grammar ----------

func (b *Bot) addGrammar(ctx context.Context, text string, ref domain.MsgRef) {
	if text == "" {
		b.send(ctx, "After <code>#grammar</code> a note is required.", nil)
		return
	}
	if b.st.RefExists(ref.ChatID, ref.MessageID) {
		b.send(ctx, "This message has already been processed.", nil)
		return
	}
	b.tg.Typing(ctx, b.chatID)
	topics := b.st.Topics()
	pick, err := b.llm.PickTopic(ctx, text, topics)
	if err != nil {
		b.send(ctx, "Failed to process note: "+failText(err)+". Nothing saved — send it again later.", nil)
		return
	}
	if !pick.IsGrammar {
		b.send(ctx, "This does not look like a grammar note, so I did not add it to the grammar base. If this is lexicon — send without <code>#grammar</code>.", nil)
		return
	}
	topic, err := b.st.Topic(pick.TopicID)
	if err != nil { // new topic
		topic = &domain.Topic{ID: pick.TopicID, Title: pick.Title, Path: "grammar/" + pick.TopicID + ".md"}
	}
	prop, err := b.llm.ProposeGrammar(ctx, text, topic.Title, topic.Points)
	if err != nil {
		b.send(ctx, "Failed to structure note: "+failText(err)+". Nothing saved — send it again later.", nil)
		return
	}
	if prop.Insufficient {
		q := prop.Question
		if q == "" {
			q = "Not enough content for a rule."
		}
		b.send(ctx, "Nothing added to the database yet: "+esc(q)+"\n\nExpand the note and send it again in full.", nil)
		return
	}
	if len(prop.Points) == 0 && len(prop.Conflicts) == 0 {
		b.send(ctx, fmt.Sprintf("Everything from the note is already in topic \"%s\". Nothing changed.", esc(topic.Title)), nil)
		return
	}
	if len(prop.Conflicts) > 0 {
		pid, err := b.st.AddPending(store.Pending{TopicID: topic.ID, Title: topic.Title, Proposal: *prop, Ref: ref})
		if err != nil {
			b.send(ctx, "Database error — note not saved.", nil)
			return
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "Note contradicts topic \"%s\":\n\n", esc(topic.Title))
		for _, c := range prop.Conflicts {
			fmt.Fprintf(&sb, "• Was: %s\n  New: %s\n  %s\n\n", esc(topic.Points[c.ExistingIndex].Text), esc(c.NewText), esc(c.Description))
		}
		sb.WriteString("What to do? Other note points will be applied together with the choice.")
		id := strconv.FormatInt(pid, 10)
		b.send(ctx, sb.String(), telegram.Kb(telegram.Row(telegram.Button("Replace", "gr:"+id+":replace"), telegram.Button("As clarification", "gr:"+id+":clarify")), telegram.Row(telegram.Button("Cancel change", "gr:"+id+":cancel"))))
		return
	}
	b.commitGrammar(ctx, topic, prop, ref, "")
}

func (b *Bot) commitGrammar(ctx context.Context, topic *domain.Topic, prop *domain.GProposal, ref domain.MsgRef, mode string) {
	refID, err := b.st.InsertRef(ref)
	if err != nil {
		b.send(ctx, "Database error — note not saved.", nil)
		return
	}
	n := domain.ApplyProposal(topic, prop, refID, mode)
	topic.Markdown = RenderTopic(topic, b.st.Refs(topicSourceIDs(topic)))
	if err := b.st.SaveTopic(topic, refID); err != nil {
		log.Printf("db save topic: %v", err)
		b.send(ctx, "Database error — note not saved.", nil)
		return
	}
	b.send(ctx, fmt.Sprintf("Topic \"%s\" updated locally: %s. GitHub sync queued, will report result.",
		esc(topic.Title), plural(n, "new point", "new points")), nil)
	b.kick()
}

func (b *Bot) grammarList(ctx context.Context) {
	ts := b.st.Topics()
	if len(ts) == 0 {
		b.send(ctx, "No grammar topics yet. Send a note with <code>#grammar</code>.", nil)
		return
	}
	status := map[string]string{"synced": "synced", "pending": "pending sync",
		"conflict": "conflict in GitHub", "local_only": "local only", "error": "sync error"}
	var sb strings.Builder
	sb.WriteString("<b>Learned grammar</b>\n\n")
	for _, t := range ts {
		u := fmt.Sprintf("https://github.com/%s/blob/%s/%s", b.cfg.GitHubRepo, b.cfg.GitHubBranch, t.Path)
		fmt.Fprintf(&sb, "• <a href=\"%s\">%s</a> — %s, %s\n", esc(u), esc(t.Title),
			plural(len(t.Points), "point", "points"), status[t.SyncStatus])
	}
	b.send(ctx, sb.String(), nil)
}

// ---------- synchronization ----------

func (b *Bot) kick() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *Bot) worker(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		for _, j := range b.st.DueJobs() {
			b.runJob(ctx, j)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-b.wake:
		}
	}
}

func (b *Bot) runJob(ctx context.Context, j store.Job) {
	if j.Type != "github_sync" {
		b.st.JobFail(j.ID, "unknown_type", false, 0)
		return
	}
	var p struct {
		TopicID string `json:"topic_id"`
	}
	_ = jsonx.Unmarshal(j.Payload, &p)
	t, err := b.st.Topic(p.TopicID)
	if err != nil {
		b.st.JobFail(j.ID, "topic_missing", false, 0)
		return
	}
	sctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	sha, err := b.gh.SyncTopic(sctx, t)
	switch {
	case err == nil:
		b.st.SetTopicSync(t.ID, "synced", sha)
		b.st.JobDone(j.ID)
		b.send(ctx, fmt.Sprintf("Topic \"%s\" synced with GitHub.", esc(t.Title)), nil)
	case errors.Is(err, github.ErrConflict):
		b.st.SetTopicSync(t.ID, "conflict", "")
		b.st.JobFail(j.ID, "conflict", false, 0)
		b.send(ctx, fmt.Sprintf("File <code>%s</code> in GitHub changed outside the bot — will not silently overwrite. Local version saved, training works.", esc(t.Path)),
			telegram.Kb(telegram.Row(telegram.Button("Overwrite with bot version", "ghforce:"+t.ID))))
	case errors.Is(err, github.ErrNoToken):
		b.st.SetTopicSync(t.ID, "local_only", "")
		b.st.JobFail(j.ID, "no_token", false, 0)
		b.send(ctx, "Topic saved locally only: GITHUB_TOKEN not set for repository write.", nil)
	default:
		log.Printf("github sync topic=%s err=%v", t.ID, err)
		b.st.SetTopicSync(t.ID, "pending", "")
		b.st.JobFail(j.ID, llm.ErrCode(err), true, j.Retries)
	}
}

func (b *Bot) forceSync(ctx context.Context, id string) {
	t, err := b.st.Topic(id)
	if err != nil {
		return
	}
	sha, err := b.gh.RemoteSHA(ctx, t.Path)
	if err != nil {
		b.send(ctx, "GitHub unavailable, try later.", nil)
		return
	}
	b.st.SetTopicSync(t.ID, "pending", sha)
	if sha == "" { // the file was deleted — create it again
		_, _ = b.st.DB.Exec(`UPDATE grammar_topics SET repository_revision='' WHERE id=?`, t.ID)
	}
	b.st.RequeueTopic(t.ID)
	b.kick()
	b.send(ctx, "Will overwrite file with bot version.", nil)
}

// ---------- buttons ----------

func (b *Bot) onCallback(ctx context.Context, cq *telegram.TGCallback) {
	d := cq.Data
	kind, arg, _ := strings.Cut(d, ":")
	dropKB := func() {
		if cq.Message != nil {
			b.tg.DropKeyboard(ctx, cq.Message.Chat.ID, cq.Message.MessageID)
		}
	}
	switch kind {
	case "view":
		b.viewBatch(ctx, arg)
	case "undo":
		dropKB()
		n, err := b.st.UndoBatch(arg)
		switch {
		case err != nil:
			b.send(ctx, "Failed to cancel — database error.", nil)
		case n == 0:
			b.send(ctx, "Nothing to cancel.", nil)
		default:
			b.send(ctx, "Addition cancelled. Previously existing expressions and their history untouched.", nil)
		}
	case "gr":
		dropKB()
		idS, mode, _ := strings.Cut(arg, ":")
		id, _ := strconv.ParseInt(idS, 10, 64)
		p, err := b.st.TakePending(id)
		if err != nil {
			b.send(ctx, "This decision has already been made.", nil)
			return
		}
		if mode == "cancel" {
			b.send(ctx, "Change cancelled, topic untouched.", nil)
			return
		}
		topic, err := b.st.Topic(p.TopicID)
		if err != nil {
			topic = &domain.Topic{ID: p.TopicID, Title: p.Title, Path: "grammar/" + p.TopicID + ".md"}
		}
		b.commitGrammar(ctx, topic, &p.Proposal, p.Ref, mode)
	case "ghforce":
		dropKB()
		b.forceSync(ctx, arg)
	case "train":
		b.startTraining(ctx)
	case "resume":
		dropKB()
		b.resume(ctx)
	case "stop":
		dropKB()
		b.stopTraining(ctx)
	case "hint", "show", "skip", "next":
		dropKB()
		b.trainingButton(ctx, kind)
	case "expl":
		id, _ := strconv.ParseInt(arg, 10, 64)
		if e, ok := b.expl[id]; ok && e != "" {
			b.send(ctx, esc(e), nil)
		} else {
			b.send(ctx, "Detailed analysis no longer available.", nil)
		}
	case "disp":
		id, _ := strconv.ParseInt(arg, 10, 64)
		ok, err := b.st.DisputeAttempt(id)
		switch {
		case err != nil:
			b.send(ctx, "Attempt not found.", nil)
		case ok:
			b.send(ctx, "Marked grading as disputed — will not affect the repetition schedule.", nil)
		default:
			b.send(ctx, "Already marked.", nil)
		}
	}
}
