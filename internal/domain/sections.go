package domain

// Sections — разделы грамматической заметки в порядке, важном для JSON-схемы.
var Sections = []string{
	"explanation",
	"usage",
	"constructions",
	"examples",
	"mistakes",
}

// SectionTitles — человекочитаемые названия разделов.
var SectionTitles = map[string]string{
	"explanation":   "Объяснение",
	"usage":         "Условия употребления",
	"constructions": "Конструкции",
	"examples":      "Примеры из материалов",
	"mistakes":      "Типичные ошибки",
}
