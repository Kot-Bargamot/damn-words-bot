# Refactoring candidates

1. [ ] internal/bot/bot.go: failText — failure messages returned to the learner via b.send ("лимит запросов Groq исчерпан", "модель не ответила вовремя", "модель недоступна или вернула некорректный ответ"); not translated now.
2. [ ] internal/bot/bot.go: menu keyboard and inline button texts are learner-facing Russian; translate once prompts are done.
3. [ ] internal/bot/train.go: plural Russian forms used in learner messages; translate once prompts are done.
4. [ ] internal/domain/grammar.go: ApplyProposal — "Clarification: " is a text prefix stored in point text. Store it as a structured flag instead of a text prefix.
5. [ ] cmd/engbot/main.go: main - the store opened by store.OpenStore is never closed (Bot.Run does not close it, and main has no st.DB.Close()), so SQLite does not get a clean WAL checkpoint on shutdown. Close it after b.Run returns and log the error; note that log.Fatalf paths skip deferred calls.
6. [ ] internal/store/store.go: OpenStore - the error from sql.Open is wrapped with the prefix "migrate:", although no migration is running at that point. Use "open database: %w".
7. [ ] internal/*/*.go: strings.Builder WriteString calls - several calls pass a concatenation (WriteString("\n\n" + esc(feedback))), which allocates a temporary string (gopls writestring). Split each into separate WriteString calls, one per operand.
8. [ ] internal/store/store.go: AddLexical (lexical_items lookup by form_key) - rows from tx.Query are iterated with rows.Next() without checking rows.Err() afterwards (gopls sqlrowserr). Add `if err := rows.Err(); err != nil { return nil, err }` after the loop; check the other rows.Next() loops in store.go too.
9. 