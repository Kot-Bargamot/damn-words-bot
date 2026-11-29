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
	"explanation":   "Explanation",
	"usage":         "Conditions of use",
	"constructions": "Constructions",
	"examples":      "Examples from the materials",
	"mistakes":      "Common mistakes",
}
