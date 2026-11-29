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

// Str — JSON Schema: строка.
func Str() map[string]any {
	return map[string]any{"type": "string"}
}

// Bool — JSON Schema: логическое.
func Bool() map[string]any {
	return map[string]any{"type": "boolean"}
}

// Int — JSON Schema: целое число.
func Int() map[string]any {
	return map[string]any{"type": "integer"}
}

// Enum — JSON Schema: строковый enum со списком допустимых значений.
func Enum(v ...string) map[string]any {
	return map[string]any{"type": "string", "enum": v}
}

// Arr — JSON Schema: массив с типом элемента.
func Arr(items map[string]any) map[string]any {
	return map[string]any{"type": "array", "items": items}
}

// Obj — JSON Schema: объект со списком обязательных полей.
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
		"meaning_ru":     Str(),
		"usage_note":     Str(),
		"example":        Str(),
		"example_origin": Enum("source", "generated"),
		"tags":           Arr(Str()),
		"ambiguous":      Bool(),
	},
		"canonical_form",
		"meaning_ru",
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
		"description_ru": Str(),
	}, "existing_index", "new_text", "description_ru")),
	"insufficient":              Bool(),
	"clarification_question_ru": Str(),
}, "points", "conflicts", "insufficient", "clarification_question_ru")

var ExSchema = Obj(map[string]any{
	"situation_ru":    Str(),
	"task_ru":         Str(),
	"hint_ru":         Str(),
	"model_answer_en": Str(),
}, "situation_ru", "task_ru", "hint_ru", "model_answer_en")

var EvalSchema = Obj(map[string]any{
	"meaning_ok":      Bool(),
	"natural_ok":      Bool(),
	"target_produced": Bool(),
	"form_ok":         Bool(),
	"grammar":         Enum("ok", "error", "not_attempted", "not_applicable"),
	"confidence":      Enum("high", "medium", "low"),
	"error_codes":     Arr(Enum(errorCodes...)),
	"feedback_ru":     Str(),
	"corrections":     Arr(Str()),
	"explanation_ru":  Str(),
},
	"meaning_ok",
	"natural_ok",
	"target_produced",
	"form_ok",
	"grammar",
	"confidence",
	"error_codes",
	"feedback_ru",
	"corrections",
	"explanation_ru",
)

var RecognitionSchema = Obj(map[string]any{
	"produced":   Bool(),
	"evidence":   Str(),
	"confidence": Enum("high", "medium", "low"),
}, "produced", "evidence", "confidence")

var DStartSchema = Obj(map[string]any{
	"role_ru":    Str(),
	"opening_en": Str(),
}, "role_ru", "opening_en")

var DReplySchema = Obj(map[string]any{
	"reply_en":        Str(),
	"corrections":     Arr(Str()),
	"used_target_ids": Arr(Int()),
	"done":            Bool(),
}, "reply_en", "corrections", "used_target_ids", "done")
