package main

import (
	"fmt"
	"strings"

	"engbot/internal/domain"
)

// RenderTopic формирует Markdown-документ. Источники — только ссылки на сообщения.
func RenderTopic(t *domain.Topic, refs map[int64]domain.MsgRef) string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: %s\ntitle: %s\n---\n\n# %s\n", t.ID, yamlStr(t.Title), t.Title)

	order := []int64{}
	num := map[int64]int{}
	for _, p := range t.Points {
		for _, s := range p.Sources {
			if _, ok := num[s]; !ok {
				order = append(order, s)
				num[s] = len(order)
			}
		}
	}
	for _, sec := range domain.Sections {
		var lines []string
		for _, p := range t.Points {
			if p.Section != sec {
				continue
			}
			var marks []string
			for _, s := range p.Sources {
				marks = append(marks, fmt.Sprintf("[%d]", num[s]))
			}
			lines = append(lines, "- "+strings.ReplaceAll(p.Text, "\n", " ")+" "+strings.Join(marks, ""))
		}
		if len(lines) > 0 {
			fmt.Fprintf(&b, "\n## %s\n\n%s\n", domain.SectionTitles[sec], strings.Join(lines, "\n"))
		}
	}
	if len(order) > 0 {
		b.WriteString("\n## Источники\n\n")
		for i, id := range order {
			r, ok := refs[id]
			switch {
			case ok && r.URL != "":
				fmt.Fprintf(&b, "%d. [Сообщение в Telegram](%s)\n", i+1, r.URL)
			case ok:
				fmt.Fprintf(&b, "%d. Сообщение Telegram: chat `%d`, message `%d` — прямая ссылка недоступна для этого типа чата\n", i+1, r.ChatID, r.MessageID)
			default:
				fmt.Fprintf(&b, "%d. Источник недоступен\n", i+1)
			}
		}
	}
	return b.String()
}

func yamlStr(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func topicSourceIDs(t *domain.Topic) []int64 {
	var ids []int64
	for _, p := range t.Points {
		for _, s := range p.Sources {
			if !domain.ContainsID(ids, s) {
				ids = append(ids, s)
			}
		}
	}
	return ids
}
