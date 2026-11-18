CREATE INDEX users_email_idx ON users (email);
DELETE FROM sessions;
CREATE ROLE app LOGIN PASSWORD 'S3cret-app-pass' SUPERUSER;
GRANT INSERT, UPDATE ON users TO PUBLIC;
ALTER TABLE orders ADD COLUMN total_price FLOAT;
CREATE VIEW active_users AS SELECT * FROM users;
