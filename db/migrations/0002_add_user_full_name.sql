-- 0002_add_user_full_name.sql
-- Add full_name column to users, backfill existing rows, and enforce NOT NULL.

ALTER TABLE users ADD COLUMN full_name VARCHAR(120);

-- Backfill any existing user rows before adding NOT NULL constraint
UPDATE users SET full_name = 'TrustWera User' WHERE full_name IS NULL;

ALTER TABLE users ALTER COLUMN full_name SET NOT NULL;
