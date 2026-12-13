-- +goose Up
-- Rename meaning_ru to translation in lexical_items table
ALTER TABLE lexical_items RENAME COLUMN meaning_ru TO translation;

-- Rewrite persisted JSON keys: exact-form replacement is safe because
-- Go's encoding/json writes no space before the colon and escapes quotes
-- inside string values, so '"old":' appears only as a key.
UPDATE pending_grammar
SET proposal_json = replace(proposal_json, '"clarification_question_ru":', '"clarification_question":')
WHERE proposal_json IS NOT NULL AND proposal_json != '' AND proposal_json LIKE '%"clarification_question_ru":%';

UPDATE pending_grammar
SET proposal_json = replace(proposal_json, '"description_ru":', '"description":')
WHERE proposal_json IS NOT NULL AND proposal_json != '' AND proposal_json LIKE '%"description_ru":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"situation_ru":', '"situation":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"situation_ru":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"task_ru":', '"task":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"task_ru":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"hint_ru":', '"hint":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"hint_ru":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"model_answer_en":', '"model_answer":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"model_answer_en":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"target_form_en":', '"target_form":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"target_form_en":%';

-- +goose Down
-- Revert translation to meaning_ru in lexical_items table
ALTER TABLE lexical_items RENAME COLUMN translation TO meaning_ru;

-- Reverse JSON key rewrites (safe: no collisions per analysis).
UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"target_form":', '"target_form_en":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"target_form":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"model_answer":', '"model_answer_en":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"model_answer":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"hint":', '"hint_ru":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"hint":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"task":', '"task_ru":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"task":%';

UPDATE sessions
SET current_exercise_json = replace(current_exercise_json, '"situation":', '"situation_ru":')
WHERE current_exercise_json IS NOT NULL AND current_exercise_json != '' AND current_exercise_json LIKE '%"situation":%';

UPDATE pending_grammar
SET proposal_json = replace(proposal_json, '"description":', '"description_ru":')
WHERE proposal_json IS NOT NULL AND proposal_json != '' AND proposal_json LIKE '%"description":%';

UPDATE pending_grammar
SET proposal_json = replace(proposal_json, '"clarification_question":', '"clarification_question_ru":')
WHERE proposal_json IS NOT NULL AND proposal_json != '' AND proposal_json LIKE '%"clarification_question":%';