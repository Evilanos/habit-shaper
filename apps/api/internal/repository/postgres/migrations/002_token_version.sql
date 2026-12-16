-- Session revocation. Every issued token carries the user's token_version;
-- bumping it (password change, "sign out everywhere") invalidates every token
-- issued before, without keeping a list of revoked tokens.
ALTER TABLE users ADD COLUMN token_version INTEGER NOT NULL DEFAULT 0;
