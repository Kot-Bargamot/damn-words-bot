package bot

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"engbot/internal/domain"
	"engbot/internal/jsonx"
	"engbot/internal/llm"
	"engbot/internal/srs"
	"engbot/internal/store"
	"engbot/internal/telegram"
)

// Live — current task state; the dialogue text lives only in memory.
type Live struct {
	SessionID int64
	Ex        *domain.Exercise
	Attempts  int
	UsedHint  bool
	Dialog    []llm.DTurn
	UserTurns int
	Spont     map[int64]bool
}

func (b *Bot) startTraining(ctx context.Context) {
	if s, _ := b.st.ActiveSession(); s != nil {
		if b.live != nil && b.live.SessionID == s.ID {
			b.send(ctx, "Тренировка уже идёт — отвечай на текущее задание или нажми «Закончить».", nil)
			return
		}
		b.resume(ctx)
		return
	}

	items := b.st.SelectTraining(b.cfg.SessionTasks, b.cfg.NewPerSession)
	if len(items) == 0 {
		b.send(ctx, "Пока нечего тренировать: повторений на сегодня нет, а новых выражений не осталось. Пришли новый материал.", nil)
		return
	}

	plan := store.Plan{
		Items:   items,
		Grammar: make([]string, len(items)),
	}

	if g := b.st.GrammarForPractice(); len(g) > 0 {
		for i := range items {
			if i%2 == 1 {
				// Every second task — combined with grammar.
				plan.Grammar[i] = g[(i/2)%len(g)]
			}
		}
	}

	id, err := b.st.NewSession(plan)
	if err != nil {
		b.send(ctx, "Ошибка базы данных, не получилось начать.", nil)
		return
	}

	b.live = &Live{
		SessionID: id,
		Spont:     map[int64]bool{},
	}

	b.send(ctx, fmt.Sprintf(
		"Начинаем: %s и мини-диалог. Отвечай по-английски своими словами.",
		plural(len(items), "задание", "задания", "заданий"),
	), nil)

	b.nextStep(ctx, 0)
}

func (b *Bot) resume(ctx context.Context) {
	s, _ := b.st.ActiveSession()
	if s == nil {
		b.send(ctx, "Активной тренировки нет.", telegram.Kb(
			telegram.Row(telegram.Button("Тренироваться", "train")),
		))
		return
	}

	// After restart, continue with a new task at the same step.
	b.live = &Live{
		SessionID: s.ID,
		Spont:     map[int64]bool{},
	}

	b.nextStep(ctx, s.Step)
}

func (b *Bot) stopTraining(ctx context.Context) {
	s, _ := b.st.ActiveSession()
	if s == nil {
		b.send(ctx, "Активной тренировки нет.", nil)
		return
	}

	b.finish(ctx, s.ID)
}

func (b *Bot) finish(ctx context.Context, sid int64) {
	b.st.FinishSession(sid)
	b.live = nil

	st := b.st.SessionStats(sid)
	var parts []string

	add := func(k, label string) {
		if st[k] > 0 {
			parts = append(parts, fmt.Sprintf("%s: %d", label, st[k]))
		}
	}

	add(srs.ResIndependent, "сам вспомнил")
	add(srs.ResHinted, "с подсказкой")
	add(srs.ResFailed, "не вспомнил")
	add(srs.ResExposed, "посмотрел ответ")
	add(srs.ResUncertain, "спорно")
	add("spontaneous", "сам использовал в диалоге")

	msg := "Тренировка завершена."
	if len(parts) > 0 {
		msg += "\n" + strings.Join(parts, " · ")
	}

	b.send(ctx, msg, menu)
}

func exButtons() *telegram.Inline {
	return telegram.Kb(
		telegram.Row(
			telegram.Button("Подсказка", "hint"),
			telegram.Button("Показать ответ", "show"),
		),
		telegram.Row(
			telegram.Button("Пропустить", "skip"),
			telegram.Button("Закончить", "stop"),
		),
	)
}

// nextStep shows task number step;
// after the tasks — a mini-dialogue, then the summary.
func (b *Bot) nextStep(ctx context.Context, step int) {
	if b.live == nil {
		return
	}

	s, _ := b.st.ActiveSession()
	if s == nil || s.ID != b.live.SessionID {
		b.live = nil
		return
	}

	n := len(s.Plan.Items)

	for ; step < n; step++ {
		it, err := b.st.Item(s.Plan.Items[step])
		if err != nil {
			continue // The unit was deleted.
		}

		var gt *domain.Topic
		if step < len(s.Plan.Grammar) {
			if gid := s.Plan.Grammar[step]; gid != "" {
				gt, _ = b.st.Topic(gid)
			}
		}

		b.tg.Typing(ctx, b.chatID)

		gen, err := b.llm.GenerateExercise(ctx, it, gt)
		if err != nil && gt != nil {
			// Try without grammar.
			gt = nil
			gen, err = b.llm.GenerateExercise(ctx, it, nil)
		}

		if err != nil {
			b.st.UpdateSession(s.ID, step, "")
			b.send(
				ctx,
				"Не получилось создать задание: "+failText(err)+". Тренировка приостановлена.",
				telegram.Kb(telegram.Row(
					telegram.Button("Попробовать снова", "resume"),
					telegram.Button("Закончить", "stop"),
				)),
			)
			b.live = nil
			return
		}

		ex := &domain.Exercise{
			Kind:   "situation",
			ItemID: it.ID,
			Gen:    *gen,
		}

		head := fmt.Sprintf("<b>Задание %d/%d</b>", step+1, n)

		if gt != nil {
			ex.Kind = "combo"
			ex.GrammarID = gt.ID
			head += " · грамматика: " + esc(gt.Title)
		}

		b.st.UpdateSession(s.ID, step, jsonx.MustJSON(ex))

		b.live.Ex = ex
		b.live.Attempts = 0
		b.live.UsedHint = false

		parts := []string{head}

		if situation := strings.TrimSpace(gen.SituationRU); situation != "" {
			parts = append(parts, esc(situation))
		}

		parts = append(parts, esc(gen.TaskRU))

		b.send(ctx, strings.Join(parts, "\n\n"), exButtons())
		return
	}

	if step == n {
		b.startDialogue(ctx, s, n)
		return
	}

	b.finish(ctx, s.ID)
}

func (b *Bot) startDialogue(ctx context.Context, s *store.Session, step int) {
	var items []*domain.Item

	for _, id := range s.Plan.Items {
		if it, err := b.st.Item(id); err == nil {
			items = append(items, it)
		}
		if len(items) == 3 {
			break
		}
	}

	if len(items) == 0 {
		b.finish(ctx, s.ID)
		return
	}

	b.tg.Typing(ctx, b.chatID)

	ds, err := b.llm.StartDialogue(ctx, items)
	if err != nil {
		b.send(ctx, "Мини-диалог не получился: "+failText(err)+".", nil)
		b.finish(ctx, s.ID)
		return
	}

	ex := &domain.Exercise{
		Kind: "dialogue",
		Role: ds.RoleRU,
	}

	for _, it := range items {
		ex.Targets = append(ex.Targets, it.ID)
	}

	b.st.UpdateSession(s.ID, step, jsonx.MustJSON(ex))

	b.live.Ex = ex
	b.live.Dialog = []llm.DTurn{{Bot: true, Text: ds.OpeningEN}}
	b.live.UserTurns = 0

	b.send(
		ctx,
		fmt.Sprintf(
			"<b>Мини-диалог</b> (до %d реплик)\n%s\n\n%s",
			b.cfg.DialogueTurns,
			esc(ds.RoleRU),
			esc(ds.OpeningEN),
		),
		telegram.Kb(telegram.Row(telegram.Button("Закончить", "stop"))),
	)
}

func (b *Bot) onAnswer(
	ctx context.Context,
	s *store.Session,
	text string,
	ref domain.MsgRef,
) {
	if b.live == nil || b.live.SessionID != s.ID || b.live.Ex == nil {
		b.send(
			ctx,
			"Есть незавершённая тренировка. Продолжим? (Чтобы добавить лексику, используй <code>/add …</code>)",
			telegram.Kb(telegram.Row(
				telegram.Button("Продолжить", "resume"),
				telegram.Button("Завершить", "stop"),
			)),
		)
		return
	}

	// Save only message identifiers, without the answer text.
	refID, _ := b.st.InsertRef(ref)

	if b.live.Ex.Kind == "dialogue" {
		b.dialogueTurn(ctx, s, text, refID)
		return
	}

	ex := b.live.Ex

	it, err := b.st.Item(ex.ItemID)
	if err != nil {
		b.nextStep(ctx, s.Step+1)
		return
	}

	var gt *domain.Topic
	if ex.GrammarID != "" {
		gt, _ = b.st.Topic(ex.GrammarID)
	}

	b.tg.Typing(ctx, b.chatID)

	ev, err := b.llm.Evaluate(ctx, ex, it, gt, text)
	if err != nil {
		b.send(
			ctx,
			"Не удалось проверить ответ: "+failText(err)+". Попробуй отправить его ещё раз или пропусти задание.",
			telegram.Kb(telegram.Row(
				telegram.Button("Пропустить", "skip"),
				telegram.Button("Закончить", "stop"),
			)),
		)
		return
	}

	b.live.Attempts++

	lexRes, gramRes := srs.Classify(ev, b.live.UsedHint)
	if gt == nil {
		gramRes = ""
	}

	if ev.Confidence == "low" {
		lexRes = srs.ResUncertain
		if gt != nil {
			gramRes = srs.ResUncertain
		}
	}

	a := store.Attempt{
		SessionID:    s.ID,
		RefID:        refID,
		ExerciseType: ex.Kind,
		AttemptNo:    b.live.Attempts,
		Result:       lexRes,
		GrammarRes:   gramRes,
		UsedHint:     b.live.UsedHint,
		Eval:         ev,
		Correction:   strings.Join(ev.Corrections, "; "),
		LexID:        it.ID,
		GrammarID:    ex.GrammarID,
	}

	// Only the first attempt changes the schedule.
	if b.live.Attempts == 1 {
		a.Snapshot = b.applySRS(
			it.ID,
			lexRes,
			ex.GrammarID,
			gramRes,
		)
	}

	aid, saveErr := b.st.AddAttempt(a)
	if saveErr != nil {
		log.Printf("db add attempt: %v", saveErr)
	} else {
		if b.expl == nil {
			b.expl = make(map[int64]string)
		}
		b.expl[aid] = ev.ExplanationRU
	}

	firstAttempt := b.live.Attempts == 1
	missingTarget := !ev.TargetProduced

	uncertain := ev.Confidence == "low" ||
		lexRes == srs.ResUncertain ||
		gramRes == srs.ResUncertain

	retry := firstAttempt && !uncertain &&
		(missingTarget ||
			lexRes == srs.ResFailed ||
			gramRes == srs.ResFailed)

	revealTarget := retry && missingTarget

	var sb strings.Builder

	switch lexRes {
	case srs.ResIndependent:
		sb.WriteString("Лексика: зачтено, самостоятельно.")
	case srs.ResHinted:
		sb.WriteString("Лексика: зачтено с подсказкой.")
	case srs.ResUncertain:
		sb.WriteString("Лексика: оценка неоднозначна.")
	default:
		sb.WriteString("Лексика: не зачтено.")
	}

	if ev.Confidence == "low" {
		sb.WriteString("\nЦелевое выражение: не удалось надёжно оценить.")
	} else if ev.TargetProduced {
		sb.WriteString("\nЦелевое выражение: использовано.")

		if ev.FormOK {
			sb.WriteString("\nФорма выражения: верна.")
		} else {
			sb.WriteString("\nФорма выражения: требует исправления.")
		}
	} else {
		sb.WriteString("\nЦелевое выражение: не использовано.")
	}

	if gt != nil {
		switch gramRes {
		case srs.ResIndependent:
			sb.WriteString("\nГрамматика: зачтено.")
		case srs.ResHinted:
			sb.WriteString("\nГрамматика: зачтено с подсказкой.")
		case srs.ResUncertain:
			sb.WriteString("\nГрамматика: оценка неоднозначна.")
		default:
			sb.WriteString("\nГрамматика: не зачтено.")
		}
	}

	// A comment is needed for a specific problem.
	// For a correct answer without the target phrase, statuses are enough.
	hasLanguageIssue := !ev.MeaningOK ||
		!ev.NaturalOK ||
		(ev.TargetProduced && !ev.FormOK) ||
		(gt != nil && ev.Grammar == "error")

	feedback := strings.TrimSpace(ev.FeedbackRU)
	if !uncertain && hasLanguageIssue && feedback != "" {
		sb.WriteString("\n\n" + esc(feedback))
	}

	// Do not reveal the ready-made sentence before the second attempt,
	// if only the target expression is shown now.
	if !uncertain && !revealTarget {
		for _, c := range ev.Corrections {
			c = strings.TrimSpace(c)
			if c != "" {
				sb.WriteString("\n• " + esc(c))
			}
		}
	}

	if uncertain {
		sb.WriteString(
			"\n\nДля неоднозначных результатов интервал повторения не изменён.",
		)
	}

	if saveErr != nil {
		sb.WriteString("\n\nНе удалось сохранить попытку в базе данных.")
	}

	aidS := strconv.FormatInt(aid, 10)

	if retry {
		if revealTarget {
			// The first attempt was already recorded with the previous UsedHint.
			// The next answer will be an answer with a hint.
			b.live.UsedHint = true

			sb.WriteString(
				"\n\nПопробуй использовать «" +
					esc(it.CanonicalForm) +
					"».",
			)
		} else {
			sb.WriteString(
				"\n\nПопробуй перевести ту же фразу ещё раз.",
			)
		}

		// Do not show the detailed breakdown before the second attempt:
		// it may contain the ready translation.
		if saveErr != nil {
			b.send(ctx, sb.String(), telegram.Kb(
				telegram.Row(
					telegram.Button("Подсказка", "hint"),
					telegram.Button("Показать ответ", "show"),
				),
				telegram.Row(
					telegram.Button("Дальше", "next"),
					telegram.Button("Закончить", "stop"),
				),
			))
		} else {
			b.send(ctx, sb.String(), telegram.Kb(
				telegram.Row(
					telegram.Button("Подсказка", "hint"),
					telegram.Button("Показать ответ", "show"),
				),
				telegram.Row(
					telegram.Button("Не согласен", "disp:"+aidS),
					telegram.Button("Дальше", "next"),
				),
				telegram.Row(telegram.Button("Закончить", "stop")),
			))
		}

		return
	}

	if b.live.Attempts > 1 && !uncertain {
		if modelAnswer := strings.TrimSpace(ex.Gen.ModelAnswer); modelAnswer != "" {
			sb.WriteString(
				"\n\nОдин из вариантов перевода: " + esc(modelAnswer),
			)
		}
	}

	if saveErr != nil {
		b.send(ctx, sb.String(), nil)
	} else {
		b.send(ctx, sb.String(), telegram.Kb(telegram.Row(
			telegram.Button("Подробнее", "expl:"+aidS),
			telegram.Button("Не согласен", "disp:"+aidS),
		)))
	}

	b.nextStep(ctx, s.Step+1)
}

// applySRS applies the result and returns a snapshot
// of previous states for rollback.
func (b *Bot) applySRS(
	itemID int64,
	lexRes, gramID, gramRes string,
) []domain.Review {
	at := time.Now()
	var snap []domain.Review

	if lexRes != srs.ResUncertain {
		r := b.st.Review("lex", strconv.FormatInt(itemID, 10))
		snap = append(snap, r)
		b.st.SaveReview(srs.ApplyOutcome(r, lexRes, at, b.cfg.Ladder))
	}

	if gramID != "" && gramRes != "" && gramRes != srs.ResUncertain {
		r := b.st.Review("gram", gramID)
		snap = append(snap, r)
		b.st.SaveReview(srs.ApplyOutcome(r, gramRes, at, b.cfg.Ladder))
	}

	return snap
}

func (b *Bot) trainingButton(ctx context.Context, kind string) {
	s, _ := b.st.ActiveSession()
	if s == nil {
		b.send(ctx, "Активной тренировки нет.", nil)
		return
	}

	if b.live == nil || b.live.SessionID != s.ID || b.live.Ex == nil {
		b.resume(ctx)
		return
	}

	ex := b.live.Ex
	if ex.Kind == "dialogue" {
		return
	}

	switch kind {
	case "hint":
		it, err := b.st.Item(ex.ItemID)
		if err != nil {
			b.send(
				ctx,
				"Выражение больше недоступно. Перехожу к следующему заданию.",
				nil,
			)
			b.nextStep(ctx, s.Step+1)
			return
		}

		b.live.UsedHint = true

		b.send(
			ctx,
			"Попробуй использовать «"+esc(it.CanonicalForm)+"».",
			telegram.Kb(
				telegram.Row(
					telegram.Button("Показать ответ", "show"),
					telegram.Button("Пропустить", "skip"),
				),
				telegram.Row(telegram.Button("Закончить", "stop")),
			),
		)

	case "show":
		it, err := b.st.Item(ex.ItemID)
		if err == nil {
			if b.live.Attempts == 0 {
				// The answer is shown before the attempt:
				// this is not independent reproduction.
				snap := b.applySRS(it.ID, srs.ResExposed, "", "")

				_, err := b.st.AddAttempt(store.Attempt{
					SessionID:    s.ID,
					ExerciseType: ex.Kind,
					AttemptNo:    1,
					Result:       srs.ResExposed,
					UsedHint:     b.live.UsedHint,
					Snapshot:     snap,
					LexID:        it.ID,
					GrammarID:    ex.GrammarID,
				})
				if err != nil {
					log.Printf("db add exposed attempt: %v", err)
				}
			}

			b.send(
				ctx,
				fmt.Sprintf(
					"<b>%s</b> — %s\nОбразец: %s",
					esc(it.CanonicalForm),
					esc(it.MeaningRU),
					esc(ex.Gen.ModelAnswer),
				),
				nil,
			)
		}

		b.nextStep(ctx, s.Step+1)

	case "skip", "next":
		b.nextStep(ctx, s.Step+1)
	}
}

func (b *Bot) dialogueTurn(
	ctx context.Context,
	s *store.Session,
	text string,
	refID int64,
) {
	var items []*domain.Item

	for _, id := range b.live.Ex.Targets {
		if it, err := b.st.Item(id); err == nil {
			items = append(items, it)
		}
	}

	last := b.live.UserTurns+1 >= b.cfg.DialogueTurns

	b.tg.Typing(ctx, b.chatID)

	r, err := b.llm.ContinueDialogue(
		ctx,
		b.live.Ex.Role,
		items,
		b.live.Dialog,
		text,
		last,
	)
	if err != nil {
		b.send(
			ctx,
			"Не удалось продолжить диалог: "+failText(err)+". Отправь реплику ещё раз или закончи.",
			telegram.Kb(telegram.Row(telegram.Button("Закончить", "stop"))),
		)
		return
	}

	b.live.UserTurns++
	b.live.Dialog = append(
		b.live.Dialog,
		llm.DTurn{Text: text},
		llm.DTurn{Bot: true, Text: r.ReplyEN},
	)

	var used []string

	for _, id := range r.UsedTargets {
		if b.live.Spont[id] {
			continue
		}

		b.live.Spont[id] = true

		rv := b.st.Review("lex", strconv.FormatInt(id, 10))
		rv.Spontaneous++
		b.st.SaveReview(rv)

		_, err := b.st.AddAttempt(store.Attempt{
			SessionID:    s.ID,
			RefID:        refID,
			ExerciseType: "dialogue",
			AttemptNo:    1,
			Result:       srs.ResIndependent,
			Spontaneous:  true,
			LexID:        id,
		})
		if err != nil {
			log.Printf("db add dialogue attempt: %v", err)
		}

		for _, it := range items {
			if it.ID == id {
				used = append(
					used,
					"<b>"+esc(it.CanonicalForm)+"</b>",
				)
			}
		}
	}

	var sb strings.Builder
	sb.WriteString(esc(r.ReplyEN))

	if len(r.Corrections) > 0 {
		sb.WriteString("\n\n<i>Поправки:</i>")
		for _, c := range r.Corrections {
			sb.WriteString("\n• " + esc(c))
		}
	}

	if len(used) > 0 {
		sb.WriteString(
			"\n\nСам использовал: " + strings.Join(used, ", "),
		)
	}

	if last || r.Done {
		b.send(ctx, sb.String(), nil)
		b.finish(ctx, s.ID)
		return
	}

	b.send(
		ctx,
		sb.String(),
		telegram.Kb(telegram.Row(telegram.Button("Закончить", "stop"))),
	)
}
