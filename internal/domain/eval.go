package domain

type Eval struct {
	MeaningOK      bool     `json:"meaning_ok"`
	NaturalOK      bool     `json:"natural_ok"`
	TargetProduced bool     `json:"target_produced"`
	FormOK         bool     `json:"form_ok"`
	Grammar        string   `json:"grammar"`
	Confidence     string   `json:"confidence"`
	ErrorCodes     []string `json:"error_codes"`
	Feedback       string   `json:"feedback"`
	Corrections    []string `json:"corrections"`
	Explanation    string   `json:"explanation"`
}
