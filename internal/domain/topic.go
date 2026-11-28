package domain

type GPoint struct {
	Section string  `json:"section"`
	Text    string  `json:"text"`
	Sources []int64 `json:"sources"`
}

type Topic struct {
	ID         string
	Title      string
	Path       string
	Points     []GPoint
	Markdown   string
	Revision   string
	SyncStatus string
}
