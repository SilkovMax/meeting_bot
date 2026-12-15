-- +goose Up
-- +goose StatementBegin
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX idx_tasks_transcript_trgm ON tasks USING gin (transcript gin_trgm_ops);
CREATE INDEX idx_tasks_summary_trgm ON tasks USING gin (summary gin_trgm_ops); 
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_tasks_summary_trgm;
DROP INDEX IF EXISTS idx_tasks_transcript_trgm;
DROP EXTENSION IF EXISTS pg_trgm;
-- +goose StatementEnd