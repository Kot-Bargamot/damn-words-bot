package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"engbot/internal/telegram"
)

func (b *Bot) progress(ctx context.Context) {
	st := b.st
	t := time.Now().Unix()
	active := st.Count(`SELECT COUNT(*) FROM lexical_items WHERE status='active'`)
	if active == 0 {
		b.send(ctx, "Dictionary is empty — send a word, phrase, or text.", nil)
		return
	}
	join := `FROM lexical_items i JOIN review_state r ON r.target_type='lex' AND r.target_id=CAST(i.id AS TEXT) WHERE i.status='active'`
	used := st.Count(`SELECT COUNT(*) ` + join + ` AND (r.independent_count>0 OR r.spontaneous_count>0)`)
	due := st.Count(`SELECT COUNT(*) `+join+` AND r.last_reviewed_at>0 AND r.next_due_at<=?`, t)
	fresh := st.Count(`SELECT COUNT(*) ` + join + ` AND r.last_reviewed_at=0`)
	sessions := st.Count(`SELECT COUNT(*) FROM sessions WHERE started_at>=?`, t-7*86400)
	checked := st.Count(`SELECT COUNT(*) FROM attempts WHERE attempt_no=1 AND spontaneous_usage=0 AND result IN ('independent','hinted','failed','exposed')`)
	indep := st.Count(`SELECT COUNT(*) FROM attempts WHERE attempt_no=1 AND spontaneous_usage=0 AND result='independent'`)
	lowData := st.Count(`SELECT COUNT(*) ` + join + ` AND (r.independent_count+r.hinted_count+r.failed_count)<3`)

	var sb strings.Builder
	sb.WriteString("<b>Progress</b>\n\n")
	fmt.Fprintf(&sb, "Expressions in dictionary: %d\nUsed independently: %d\nDue now: %d (+ new: %d)\nTrainings in 7 days: %d\n",
		active, used, due, fresh, sessions)
	if checked > 0 {
		fmt.Fprintf(&sb, "Independent recalls: %d%% (%d of %d)\n", indep*100/checked, indep, checked)
	}
	if lowData > 0 {
		fmt.Fprintf(&sb, "Insufficient data for assessment (less than 3 attempts): %d\n", lowData)
	}

	rows, err := st.DB.Query(`SELECT i.canonical_form, r.failed_count ` + join + ` AND r.failed_count>=2 ORDER BY r.failed_count DESC LIMIT 5`)
	if err == nil {
		var lines []string
		for rows.Next() {
			var f string
			var n int
			_ = rows.Scan(&f, &n)
			lines = append(lines, fmt.Sprintf("• %s — %d", esc(f), n))
		}
		rows.Close()
		if len(lines) > 0 {
			sb.WriteString("\n<b>Often not recalled:</b>\n" + strings.Join(lines, "\n") + "\n")
		}
	}
	rows, err = st.DB.Query(`SELECT g.title FROM grammar_topics g JOIN review_state r ON r.target_type='gram' AND r.target_id=g.id
		WHERE r.failed_count>0 AND r.next_due_at<=? ORDER BY r.failed_count DESC LIMIT 5`, t+86400)
	if err == nil {
		var lines []string
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			lines = append(lines, "• "+esc(s))
		}
		rows.Close()
		if len(lines) > 0 {
			sb.WriteString("\n<b>Grammar needing practice:</b>\n" + strings.Join(lines, "\n") + "\n")
		}
	}
	b.send(ctx, sb.String(), telegram.Kb(telegram.Row(telegram.Button("Train", "train"))))
}
