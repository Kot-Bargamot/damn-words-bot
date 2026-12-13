package domain

type Item struct {
	ID            int64
	CanonicalForm string
	Translation   string
	UsageNote     string
	Example       string
	ExampleOrigin string
	Tags          []string
	Ambiguous     bool
}

type LexCandidate struct {
	CanonicalForm string   `json:"canonical_form"`
	Translation   string   `json:"translation"`
	UsageNote     string   `json:"usage_note"`
	Example       string   `json:"example"`
	ExampleOrigin string   `json:"example_origin"`
	Tags          []string `json:"tags"`
	Ambiguous     bool     `json:"ambiguous"`
}
