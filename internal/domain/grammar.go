package domain

import "strings"

type GPointIn struct {
	Section string `json:"section"`
	Text    string `json:"text"`
}

type GConflict struct {
	ExistingIndex int    `json:"existing_index"`
	NewText       string `json:"new_text"`
	Description   string `json:"description_ru"`
}

type GProposal struct {
	Points       []GPointIn  `json:"points"`
	Conflicts    []GConflict `json:"conflicts"`
	Insufficient bool        `json:"insufficient"`
	Question     string      `json:"clarification_question_ru"`
}

func normPoint(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func ContainsID(s []int64, v int64) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// ApplyProposal applies changes to a topic. mode: "" (no conflicts), "replace", "clarify".
func ApplyProposal(t *Topic, p *GProposal, refID int64, mode string) int {
	changed := 0
	for _, c := range p.Conflicts {
		if c.ExistingIndex < 0 || c.ExistingIndex >= len(t.Points) {
			continue
		}
		switch mode {
		case "replace":
			t.Points[c.ExistingIndex].Text = c.NewText
			t.Points[c.ExistingIndex].Sources = []int64{refID}
			changed++
		case "clarify":
			t.Points = append(t.Points, GPoint{Section: t.Points[c.ExistingIndex].Section,
				Text: "Clarification: " + c.NewText, Sources: []int64{refID}})
			changed++
		}
	}
	for _, np := range p.Points {
		dup := false
		for i := range t.Points {
			if t.Points[i].Section == np.Section && normPoint(t.Points[i].Text) == normPoint(np.Text) {
				dup = true
				if !ContainsID(t.Points[i].Sources, refID) {
					t.Points[i].Sources = append(t.Points[i].Sources, refID)
				}
			}
		}
		if !dup {
			t.Points = append(t.Points, GPoint{Section: np.Section, Text: strings.TrimSpace(np.Text), Sources: []int64{refID}})
			changed++
		}
	}
	return changed
}
