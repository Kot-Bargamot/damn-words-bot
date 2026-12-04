# Refactoring candidates

- [ ] internal/schema/schema.go: *_ru fields and database columns (meaning_ru, task_ru, situation_ru, feedback_ru, hint_ru) — rename to English names once all prompts are translated. Note that meaning_ru stays Russian in content by design.
- [ ] internal/bot/bot.go: failText — failure messages returned to the learner via b.send ("лимит запросов Groq исчерпан", "модель не ответила вовремя", "модель недоступна или вернула некорректный ответ"); not translated now.
- [ ] internal/bot/bot.go: menu keyboard and inline button texts are learner-facing Russian; translate once prompts are done.
- [ ] internal/bot/train.go: plural Russian forms used in learner messages; translate once prompts are done.
- [ ] internal/schema and domain: meaning_ru etc. — fields named *_ru now hold English text in some cases (usage_note is English; clarification_question_ru will be English). Rename fields consistently in one step.
- [ ] internal/domain/grammar.go: ApplyProposal — "Clarification: " is a text prefix stored in point text. Store it as a structured flag instead of a text prefix.
- [ ] cmd/engbot/main.go: main - the store opened by store.OpenStore is never closed (Bot.Run does not close it, and main has no st.DB.Close()), so SQLite does not get a clean WAL checkpoint on shutdown. Close it after b.Run returns and log the error; note that log.Fatalf paths skip deferred calls.
- [ ] internal/store/store.go: OpenStore - the error from sql.Open is wrapped with the prefix "migrate:", although no migration is running at that point. Use "open database: %w".
