-- +goose Up
-- The schema stores no original message text: only identifiers and links.
CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS message_refs (
  id INTEGER PRIMARY KEY, chat_id INTEGER NOT NULL, message_id INTEGER NOT NULL,
  source_url TEXT, material_type TEXT NOT NULL, created_at INTEGER NOT NULL,
  UNIQUE(chat_id, message_id));
CREATE TABLE IF NOT EXISTS lexical_items (
  id INTEGER PRIMARY KEY, canonical_form TEXT NOT NULL, form_key TEXT NOT NULL,
  meaning_ru TEXT NOT NULL, usage_note TEXT NOT NULL DEFAULT '', example TEXT NOT NULL DEFAULT '',
  example_origin TEXT NOT NULL, tags TEXT NOT NULL DEFAULT '[]', ambiguous INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'active', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS lex_form ON lexical_items(form_key);
CREATE TABLE IF NOT EXISTS lexical_item_sources (
  lexical_item_id INTEGER NOT NULL, message_ref_id INTEGER NOT NULL,
  PRIMARY KEY(lexical_item_id, message_ref_id));
CREATE TABLE IF NOT EXISTS add_batches (
  batch_id TEXT NOT NULL, lexical_item_id INTEGER NOT NULL, created_new INTEGER NOT NULL,
  message_ref_id INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS grammar_topics (
  id TEXT PRIMARY KEY, title TEXT NOT NULL, repository_path TEXT NOT NULL,
  points_json TEXT NOT NULL DEFAULT '[]', content_markdown TEXT NOT NULL DEFAULT '',
  repository_revision TEXT NOT NULL DEFAULT '', sync_status TEXT NOT NULL DEFAULT 'pending',
  created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS grammar_topic_sources (
  grammar_topic_id TEXT NOT NULL, message_ref_id INTEGER NOT NULL,
  PRIMARY KEY(grammar_topic_id, message_ref_id));
CREATE TABLE IF NOT EXISTS pending_grammar (
  id INTEGER PRIMARY KEY, topic_id TEXT NOT NULL, title TEXT NOT NULL, proposal_json TEXT NOT NULL,
  chat_id INTEGER NOT NULL, message_id INTEGER NOT NULL, source_url TEXT, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY, status TEXT NOT NULL, current_step INTEGER NOT NULL DEFAULT 0,
  plan_json TEXT NOT NULL, current_exercise_json TEXT NOT NULL DEFAULT '',
  started_at INTEGER NOT NULL, finished_at INTEGER);
CREATE TABLE IF NOT EXISTS attempts (
  id INTEGER PRIMARY KEY, session_id INTEGER NOT NULL, message_ref_id INTEGER,
  exercise_type TEXT NOT NULL, attempt_no INTEGER NOT NULL, result TEXT NOT NULL,
  grammar_result TEXT NOT NULL DEFAULT '', used_hint INTEGER NOT NULL DEFAULT 0,
  meaning_ok INTEGER, target_produced INTEGER, form_ok INTEGER, grammar_ok TEXT,
  confidence TEXT, error_codes TEXT NOT NULL DEFAULT '[]', correction TEXT NOT NULL DEFAULT '',
  spontaneous_usage INTEGER NOT NULL DEFAULT 0, srs_snapshot TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS attempt_targets (
  attempt_id INTEGER NOT NULL, target_type TEXT NOT NULL, target_id TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS review_state (
  target_type TEXT NOT NULL, target_id TEXT NOT NULL, stage INTEGER NOT NULL DEFAULT -1,
  next_due_at INTEGER NOT NULL, last_reviewed_at INTEGER NOT NULL DEFAULT 0,
  independent_count INTEGER NOT NULL DEFAULT 0, hinted_count INTEGER NOT NULL DEFAULT 0,
  failed_count INTEGER NOT NULL DEFAULT 0, spontaneous_count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(target_type, target_id));
CREATE TABLE IF NOT EXISTS jobs (
  id INTEGER PRIMARY KEY, type TEXT NOT NULL, derived_payload_json TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending', retry_count INTEGER NOT NULL DEFAULT 0,
  next_attempt_at INTEGER NOT NULL, last_error_code TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);

-- +goose Down
-- Down for the initial migration is for development only.
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS review_state;
DROP TABLE IF EXISTS attempt_targets;
DROP TABLE IF EXISTS attempts;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS pending_grammar;
DROP TABLE IF EXISTS grammar_topic_sources;
DROP TABLE IF EXISTS grammar_topics;
DROP TABLE IF EXISTS add_batches;
DROP TABLE IF EXISTS lexical_item_sources;
DROP TABLE IF EXISTS lexical_items;
DROP TABLE IF EXISTS message_refs;
DROP TABLE IF EXISTS kv;
