ALTER TABLE issues ADD COLUMN IF NOT EXISTS type TEXT NOT NULL DEFAULT 'task';
ALTER TABLE issues ADD COLUMN IF NOT EXISTS parent_id UUID NULL REFERENCES issues(id) ON DELETE SET NULL;
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'issues_type_check'
    ) THEN
        ALTER TABLE issues ADD CONSTRAINT issues_type_check CHECK (type IN ('epic','story','task','bug','subtask'));
    END IF;
END
$$;

ALTER TABLE comments ADD COLUMN IF NOT EXISTS parent_id UUID NULL REFERENCES comments(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_issues_parent ON issues(parent_id);
CREATE INDEX IF NOT EXISTS idx_comments_parent ON comments(parent_id);
