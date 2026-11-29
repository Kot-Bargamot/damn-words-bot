package domain

type ExerciseGen struct {
	SituationRU  string `json:"situation_ru"`
	TaskRU       string `json:"task_ru"`
	HintRU       string `json:"hint_ru"`
	ModelAnswer  string `json:"model_answer_en"`
	TargetFormEN string `json:"target_form_en"`
}

type Exercise struct {
	Kind      string      `json:"kind"` // situation | combo | dialogue
	ItemID    int64       `json:"item_id,omitempty"`
	GrammarID string      `json:"grammar_id,omitempty"`
	Gen       ExerciseGen `json:"gen"`
	Targets   []int64     `json:"targets,omitempty"`
	Role      string      `json:"role,omitempty"`
}
