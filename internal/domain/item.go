package domain

type Item struct {
	ID            int64
	CanonicalForm string
	MeaningRU     string
	UsageNote     string
	Example       string
	ExampleOrigin string
	Tags          []string
	Ambiguous     bool
}

type LexCandidate struct {
	CanonicalForm string   `json:"canonical_form"`
	MeaningRU     string   `json:"meaning_ru"`
	UsageNote     string   `json:"usage_note"`
	Example       string   `json:"example"`
	ExampleOrigin string   `json:"example_origin"`
	Tags          []string `json:"tags"`
	Ambiguous     bool     `json:"ambiguous"`
}
