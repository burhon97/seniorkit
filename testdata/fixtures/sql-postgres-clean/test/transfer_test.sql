BEGIN;
SELECT plan(2);

INSERT INTO accounts (owner_id, balance) VALUES (1, 100), (2, 0);
SELECT lives_ok($$ SELECT transfer(1, 2, 40) $$, 'transfer succeeds');
SELECT throws_ok($$ SELECT transfer(1, 2, -1) $$, '22023');

SELECT finish();
ROLLBACK;
