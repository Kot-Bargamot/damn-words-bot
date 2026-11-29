package domain

// Sections — grammar note sections in the order important for the JSON schema.
var Sections = []string{
	"explanation",
	"usage",
	"constructions",
	"examples",
	"mistakes",
}

// SectionTitles — human-readable section titles.
var SectionTitles = map[string]string{
	"explanation":   "Объяснение",
	"usage":         "Условия употребления",
	"constructions": "Конструкции",
	"examples":      "Примеры из материалов",
	"mistakes":      "Типичные ошибки",
}
