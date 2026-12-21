-- +goose Up
-- +goose StatementBegin
CREATE TYPE user_role AS ENUM ('admin', 'tutor', 'student');
CREATE TYPE program_type AS ENUM ('A', 'B', 'C');
CREATE TYPE exam_status AS ENUM ('draft', 'published', 'closed');
CREATE TYPE attempt_status AS ENUM ('in_progress', 'submitted', 'graded', 'expired');

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    identifier VARCHAR(64) UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    full_name VARCHAR(120) NOT NULL,
    role user_role NOT NULL,
    program program_type NULL,
    rombel VARCHAR(64) NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_student_program CHECK (role <> 'student' OR program IS NOT NULL)
);

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash VARCHAR(128) UNIQUE NOT NULL,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_mode VARCHAR(24) NOT NULL DEFAULT 'web' CHECK (client_mode IN ('web', 'exam_browser')),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE questions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author_id UUID NOT NULL REFERENCES users(id),
    program program_type NOT NULL,
    subject VARCHAR(80) NOT NULL,
    prompt TEXT NOT NULL,
    media_path TEXT NULL,
    options_json JSONB NOT NULL,
    correct_option VARCHAR(8) NOT NULL,
    points NUMERIC(6,2) NOT NULL DEFAULT 1 CHECK (points > 0),
    is_archived BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE exams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(32) UNIQUE NOT NULL,
    title VARCHAR(160) NOT NULL,
    program program_type NOT NULL,
    subject VARCHAR(80) NOT NULL,
    duration_minutes INT NOT NULL CHECK (duration_minutes > 0),
    open_at TIMESTAMPTZ NOT NULL,
    close_at TIMESTAMPTZ NOT NULL CHECK (close_at > open_at),
    token_hash VARCHAR(128) NULL,
    shuffle_questions BOOLEAN NOT NULL DEFAULT TRUE,
    shuffle_options BOOLEAN NOT NULL DEFAULT TRUE,
    requires_exam_browser BOOLEAN NOT NULL DEFAULT FALSE,
    show_result_immediately BOOLEAN NOT NULL DEFAULT FALSE,
    results_published_at TIMESTAMPTZ NULL,
    status exam_status NOT NULL DEFAULT 'draft',
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE exam_questions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    exam_id UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES questions(id),
    order_no INT NOT NULL,
    points_override NUMERIC(6,2) NULL CHECK (points_override IS NULL OR points_override > 0),
    prompt_snapshot TEXT NOT NULL,
    media_path_snapshot TEXT NULL,
    options_snapshot_json JSONB NOT NULL,
    correct_option_snapshot VARCHAR(8) NOT NULL,
    points_snapshot NUMERIC(6,2) NOT NULL,
    UNIQUE (exam_id, question_id)
);

CREATE TABLE exam_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    exam_id UUID NOT NULL REFERENCES exams(id),
    student_id UUID NOT NULL REFERENCES users(id),
    shuffle_seed BIGINT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at > started_at),
    submitted_at TIMESTAMPTZ NULL,
    status attempt_status NOT NULL DEFAULT 'in_progress',
    client_platform VARCHAR(32) NULL,
    violation_count INT NOT NULL DEFAULT 0,
    score_total NUMERIC(8,2) NULL,
    max_score NUMERIC(8,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (exam_id, student_id)
);

CREATE TABLE attempt_answers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    attempt_id UUID NOT NULL REFERENCES exam_attempts(id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES questions(id),
    selected_option VARCHAR(8) NULL,
    is_flagged BOOLEAN NOT NULL DEFAULT FALSE,
    client_updated_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (attempt_id, question_id)
);

CREATE TABLE exam_events (
    id BIGSERIAL PRIMARY KEY,
    attempt_id UUID NOT NULL REFERENCES exam_attempts(id) ON DELETE CASCADE,
    event_type VARCHAR(32) NOT NULL,
    metadata_json JSONB NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_role_program ON users(role, program);
CREATE INDEX idx_questions_filter ON questions(program, subject, is_archived);
CREATE INDEX idx_exams_schedule ON exams(status, program, open_at, close_at);
CREATE INDEX idx_attempts_exam_status ON exam_attempts(exam_id, status);
CREATE INDEX idx_events_attempt_time ON exam_events(attempt_id, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_events_attempt_time;
DROP INDEX IF EXISTS idx_attempts_exam_status;
DROP INDEX IF EXISTS idx_exams_schedule;
DROP INDEX IF EXISTS idx_questions_filter;
DROP INDEX IF EXISTS idx_users_role_program;

DROP TABLE IF EXISTS exam_events;
DROP TABLE IF EXISTS attempt_answers;
DROP TABLE IF EXISTS exam_attempts;
DROP TABLE IF EXISTS exam_questions;
DROP TABLE IF EXISTS exams;
DROP TABLE IF EXISTS questions;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;

DROP TYPE IF EXISTS attempt_status;
DROP TYPE IF EXISTS exam_status;
DROP TYPE IF EXISTS program_type;
DROP TYPE IF EXISTS user_role;
-- +goose StatementEnd
