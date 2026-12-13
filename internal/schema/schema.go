package schema

import "engbot/internal/domain"

var errorCodes = []string{
	"wrong_form",
	"wrong_word",
	"grammar",
	"meaning",
	"unnatural",
	"spelling",
	"article",
	"preposition",
	"other",
}

// Str — JSON Schema: string.
func Str() map[string]any {
	return map[string]any{"type": "string"}
}

// Bool — JSON Schema: boolean.
func Bool() map[string]any {
	return map[string]any{"type": "boolean"}
}

// Int — JSON Schema: integer.
func Int() map[string]any {
	return map[string]any{"type": "integer"}
}

// Enum — JSON Schema: string enum with allowed values.
func Enum(v ...string) map[string]any {
	return map[string]any{"type": "string", "enum": v}
}

// Arr — JSON Schema: array with element type.
func Arr(items map[string]any) map[string]any {
	return map[string]any{"type": "array", "items": items}
}

// Obj — JSON Schema: object with required fields.
func Obj(props map[string]any, req ...string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           props,
		"required":             req,
		"additionalProperties": false,
	}
}

var LexSchema = Obj(map[string]any{
	"items": Arr(Obj(map[string]any{
		"canonical_form": Str(),
		"translation":    Str(),
		"usage_note":     Str(),
		"example":        Str(),
		"example_origin": Enum("source", "generated"),
		"tags":           Arr(Str()),
		"ambiguous":      Bool(),
	},
		"canonical_form",
		"translation",
		"usage_note",
		"example",
		"example_origin",
		"tags",
		"ambiguous",
	)),
	"more_available": Bool(),
}, "items", "more_available")

var PickSchema = Obj(map[string]any{
	"is_grammar": Bool(),
	"topic_id":   Str(),
	"title":      Str(),
	"is_new":     Bool(),
}, "is_grammar", "topic_id", "title", "is_new")

var ProposalSchema = Obj(map[string]any{
	"points": Arr(Obj(map[string]any{
		"section": Enum(domain.Sections...),
		"text":    Str(),
	}, "section", "text")),
	"conflicts": Arr(Obj(map[string]any{
		"existing_index": Int(),
		"new_text":       Str(),
		"description":    Str(),
	}, "existing_index", "new_text", "description")),
	"insufficient":           Bool(),
	"clarification_question": Str(),
}, "points", "conflicts", "insufficient", "clarification_question")

var ExSchema = Obj(map[string]any{
	"situation":    Str(),
	"task":         Str(),
	"hint":         Str(),
	"model_answer": Str(),
	"target_form":  Str(),
}, "situation", "task", "hint", "model_answer", "target_form")

var EvalSchema = Obj(map[string]any{
	"meaning_ok":      Bool(),
	"natural_ok":      Bool(),
	"target_produced": Bool(),
	"form_ok":         Bool(),
	"grammar":         Enum("ok", "error", "not_attempted", "not_applicable"),
	"confidence":      Enum("high", "medium", "low"),
	"error_codes":     Arr(Enum(errorCodes...)),
	"feedback":        Str(),
	"corrections":     Arr(Str()),
	"explanation":     Str(),
},
	"meaning_ok",
	"natural_ok",
	"target_produced",
	"form_ok",
	"grammar",
	"confidence",
	"error_codes",
	"feedback",
	"corrections",
	"explanation",
)

var RecognitionSchema = Obj(map[string]any{
	"produced":   Bool(),
	"evidence":   Str(),
	"confidence": Enum("high", "medium", "low"),
}, "produced", "evidence", "confidence")

var DStartSchema = Obj(map[string]any{
	"role":       Str(),
	"opening_en": Str(),
}, "role", "opening_en")

var DReplySchema = Obj(map[string]any{
	"reply_en":        Str(),
	"corrections":     Arr(Str()),
	"used_target_ids": Arr(Int()),
	"done":            Bool(),
}, "reply_en", "corrections", "used_target_ids", "done")
