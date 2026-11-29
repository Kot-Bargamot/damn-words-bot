# Refactoring candidates

- [ ] internal/schema/schema.go: *_ru fields and database columns (meaning_ru, task_ru, situation_ru, feedback_ru, hint_ru) — rename to English names once all prompts are translated. Note that meaning_ru stays Russian in content by design.
- [x] internal/github/github.go: ErrConflict — sentinel error compared with errors.Is in bot.go runJob; message translated to English (safe: text never compared or shown to learner).
- [x] internal/github/github.go: ErrNoToken — sentinel error compared with errors.Is in bot.go runJob; message translated to English (safe: text never compared or shown to learner).
- [x] internal/llm/groq.go: ErrQuota — sentinel error compared with errors.Is in llm.go ErrCode and bot.go failText; message translated to English (safe: text never compared or shown to learner).
- [x] internal/llm/groq.go: errSchema — sentinel error compared with errors.Is in groq.go JSON and llm.go ErrCode; message translated to English (safe: text never compared or shown to learner).
- [ ] internal/bot/bot.go: failText — failure messages returned to the learner via b.send ("лимит запросов Groq исчерпан", "модель не ответила вовремя", "модель недоступна или вернула некорректный ответ"); not translated now.
- [ ] internal/bot/bot.go: menu keyboard and inline button texts are learner-facing Russian; translate once prompts are done.
- [ ] internal/bot/train.go: plural Russian forms used in learner messages; translate once prompts are done.
