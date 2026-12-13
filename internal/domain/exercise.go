package domain

type ExerciseGen struct {
	Situation   string `json:"situation"`
	Task        string `json:"task"`
	Hint        string `json:"hint"`
	ModelAnswer string `json:"model_answer"`
	TargetForm  string `json:"target_form"`
}

type Exercise struct {
	Kind      string      `json:"kind"` // situation | combo | dialogue
	ItemID    int64       `json:"item_id,omitempty"`
	GrammarID string      `json:"grammar_id,omitempty"`
	Gen       ExerciseGen `json:"gen"`
	Targets   []int64     `json:"targets,omitempty"`
	Role      string      `json:"role,omitempty"`
}
