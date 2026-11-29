package domain

type Review struct {
	TargetType   string `json:"t"`
	TargetID     string `json:"id"`
	Stage        int    `json:"s"`
	NextDue      int64  `json:"d"`
	LastReviewed int64  `json:"l"`
	Independent  int    `json:"i"`
	Hinted       int    `json:"h"`
	Failed       int    `json:"f"`
	Spontaneous  int    `json:"sp"`
}
