CREATE TABLE jobs (
	id          TEXT PRIMARY KEY,
	source      TEXT NOT NULL,
	external_id TEXT NOT NULL,
	dedupe_key  TEXT NOT NULL,
	url         TEXT NOT NULL,
	title       TEXT NOT NULL,
	company     TEXT NOT NULL,
	location    TEXT NOT NULL,
	remote      TEXT NOT NULL,
	salary      TEXT,
	tags        TEXT NOT NULL,
	description TEXT NOT NULL,
	search_text TEXT NOT NULL,
	posted_at   TEXT NOT NULL,
	fetched_at  TEXT NOT NULL,
	state       TEXT NOT NULL,
	state_at    TEXT NOT NULL
);

CREATE INDEX jobs_dedupe_key ON jobs (dedupe_key);
CREATE INDEX jobs_posted ON jobs (posted_at DESC, id);
CREATE INDEX jobs_state ON jobs (state);
CREATE INDEX jobs_source ON jobs (source COLLATE NOCASE);

CREATE TABLE scores (
	id             INTEGER PRIMARY KEY,
	job_id         TEXT NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
	content_hash   TEXT NOT NULL,
	profile_hash   TEXT NOT NULL,
	model          TEXT NOT NULL,
	prompt_version TEXT NOT NULL,
	value          INTEGER NOT NULL,
	verdict        TEXT NOT NULL,
	reasons        TEXT NOT NULL,
	matched        TEXT NOT NULL,
	missing        TEXT NOT NULL,
	tokens_in      INTEGER NOT NULL,
	tokens_out     INTEGER NOT NULL,
	scored_at      TEXT NOT NULL,
	UNIQUE (job_id, content_hash, profile_hash, model, prompt_version)
);

CREATE INDEX scores_key ON scores (content_hash, profile_hash, model, prompt_version, scored_at);
CREATE INDEX scores_job ON scores (job_id, scored_at);
CREATE INDEX scores_scored_at ON scores (scored_at);

CREATE TABLE latest_scores (
	job_id   TEXT PRIMARY KEY REFERENCES jobs (id) ON DELETE CASCADE,
	score_id INTEGER NOT NULL REFERENCES scores (id) ON DELETE CASCADE,
	value    INTEGER NOT NULL
);

CREATE INDEX latest_scores_value ON latest_scores (value);

CREATE TABLE searches (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	name         TEXT NOT NULL,
	keywords     TEXT NOT NULL,
	exclude      TEXT NOT NULL,
	locations    TEXT NOT NULL,
	remote_only  INTEGER NOT NULL,
	max_age_days INTEGER NOT NULL,
	sources      TEXT NOT NULL,
	enabled      INTEGER NOT NULL
);

CREATE TABLE profile (
	id   INTEGER PRIMARY KEY CHECK (id = 1),
	data TEXT NOT NULL
);

CREATE TABLE settings (
	id   INTEGER PRIMARY KEY CHECK (id = 1),
	data TEXT NOT NULL
);

CREATE TABLE runs (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	trigger     TEXT NOT NULL,
	started_at  TEXT NOT NULL,
	finished_at TEXT,
	fetched     INTEGER NOT NULL DEFAULT 0,
	fresh       INTEGER NOT NULL DEFAULT 0,
	filtered    INTEGER NOT NULL DEFAULT 0,
	scored      INTEGER NOT NULL DEFAULT 0,
	alerted     INTEGER NOT NULL DEFAULT 0,
	errors      TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE source_runs (
	source  TEXT PRIMARY KEY,
	last_at TEXT NOT NULL
);
