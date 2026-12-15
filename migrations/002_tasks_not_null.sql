-- +goose Up
-- +goose StatementBegin
UPDATE tasks SET transcript = '' WHERE transcript IS NULL;
UPDATE tasks SET summary = '' WHERE summary IS NULL;
UPDATE tasks SET error_msg = '' WHERE error_msg IS NULL;

ALTER TABLE tasks ALTER COLUMN transcript SET DEFAULT '';
ALTER TABLE tasks ALTER COLUMN transcript SET NOT NULL;
ALTER TABLE tasks ALTER COLUMN summary SET DEFAULT '';
ALTER TABLE tasks ALTER COLUMN summary SET NOT NULL;
ALTER TABLE tasks ALTER COLUMN error_msg SET DEFAULT '';
ALTER TABLE tasks ALTER COLUMN error_msg SET NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE tasks ALTER COLUMN transcript DROP NOT NULL;
ALTER TABLE tasks ALTER COLUMN transcript DROP DEFAULT;
ALTER TABLE tasks ALTER COLUMN summary DROP NOT NULL;
ALTER TABLE tasks ALTER COLUMN summary DROP DEFAULT;
ALTER TABLE tasks ALTER COLUMN error_msg DROP NOT NULL;
ALTER TABLE tasks ALTER COLUMN error_msg DROP DEFAULT;
-- +goose StatementEnd