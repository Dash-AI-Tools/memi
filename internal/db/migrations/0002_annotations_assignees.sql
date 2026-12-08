-- Notes appended to an entry by people and agents. Attribution mirrors entries.
CREATE TABLE entry_annotations (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    entry_id      uuid NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    collection_id uuid NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    body          text NOT NULL,
    created_by    uuid REFERENCES users(id) ON DELETE SET NULL,
    token_id      uuid REFERENCES api_tokens(id) ON DELETE SET NULL,
    created_via   text NOT NULL DEFAULT 'web',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX entry_annotations_entry_idx ON entry_annotations (entry_id, created_at);

-- Who should act on an entry: members (user_id) and agents (token_id).
CREATE TABLE entry_assignees (
    entry_id    uuid NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    user_id     uuid REFERENCES users(id) ON DELETE CASCADE,
    token_id    uuid REFERENCES api_tokens(id) ON DELETE CASCADE,
    assigned_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((user_id IS NULL) <> (token_id IS NULL))
);
CREATE UNIQUE INDEX entry_assignees_entry_user_idx ON entry_assignees (entry_id, user_id) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX entry_assignees_entry_token_idx ON entry_assignees (entry_id, token_id) WHERE token_id IS NOT NULL;
CREATE INDEX entry_assignees_user_idx ON entry_assignees (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX entry_assignees_token_idx ON entry_assignees (token_id) WHERE token_id IS NOT NULL;
