-- Campus Wallet schema. Simulated funds only.
-- A balance is SUM(ledger_entries.amount) for the account; nothing stores it.

CREATE TABLE accounts (
  id           text PRIMARY KEY,
  kind         text NOT NULL CHECK (kind IN ('user','merchant','biller','system')),
  display_name text NOT NULL,
  currency     char(3) NOT NULL DEFAULT 'THB' CHECK (currency = 'THB')
);

-- One row per successful money movement. Also the idempotency record (failures store nothing).
CREATE TABLE transactions (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind            text   NOT NULL CHECK (kind IN ('topup','transfer','payment')),
  actor_id        text   NOT NULL REFERENCES accounts(id),
  amount          bigint NOT NULL CHECK (amount > 0),
  idempotency_key text   NOT NULL CHECK (length(idempotency_key) BETWEEN 1 AND 255),
  request_hash    bytea  NOT NULL CHECK (length(request_hash) = 32),
  reply_balance   bigint NOT NULL,           -- frozen 201 body; never read for decisions
  created_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
  UNIQUE (actor_id, idempotency_key)         -- keys scoped per user
);

CREATE TABLE ledger_entries (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  transaction_id uuid   NOT NULL REFERENCES transactions(id),
  account_id     text   NOT NULL REFERENCES accounts(id),
  amount         bigint NOT NULL CHECK (amount <> 0),   -- signed satang
  UNIQUE (transaction_id, account_id)
);
CREATE INDEX ledger_entries_account_idx ON ledger_entries (account_id, id DESC) INCLUDE (amount, transaction_id);

-- Safety nets. They only catch bugs: Go decides every rule and returns the typed 4xx.

CREATE FUNCTION reject_ledger_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append-only: % rejected', TG_TABLE_NAME, TG_OP
    USING ERRCODE = 'restrict_violation';
END
$$;

CREATE TRIGGER transactions_append_only BEFORE UPDATE OR DELETE ON transactions
  FOR EACH ROW EXECUTE FUNCTION reject_ledger_change();
CREATE TRIGGER transactions_no_truncate BEFORE TRUNCATE ON transactions
  FOR EACH STATEMENT EXECUTE FUNCTION reject_ledger_change();
CREATE TRIGGER ledger_entries_append_only BEFORE UPDATE OR DELETE ON ledger_entries
  FOR EACH ROW EXECUTE FUNCTION reject_ledger_change();
CREATE TRIGGER ledger_entries_no_truncate BEFORE TRUNCATE ON ledger_entries
  FOR EACH STATEMENT EXECUTE FUNCTION reject_ledger_change();

-- At COMMIT: each transaction has exactly two entries summing to 0, and every
-- non-system account debited by it keeps SUM(amount) >= 0. It fires for the
-- transaction row too, so a transaction without entries cannot commit. The
-- debited account's row is locked before the SUM, so two debits of one account
-- cannot both pass the check before seeing each other.
CREATE FUNCTION check_ledger_transaction() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  tid     uuid;
  n       bigint;
  total   bigint;
  debited text;
BEGIN
  IF TG_TABLE_NAME = 'transactions' THEN
    tid := NEW.id;
  ELSE
    tid := NEW.transaction_id;
  END IF;

  SELECT count(*), COALESCE(SUM(amount), 0) INTO n, total
    FROM ledger_entries WHERE transaction_id = tid;
  IF n <> 2 OR total <> 0 THEN
    RAISE EXCEPTION 'transaction % is unbalanced: % entries summing to %', tid, n, total
      USING ERRCODE = 'check_violation';
  END IF;

  FOR debited IN
    SELECT e.account_id FROM ledger_entries e JOIN accounts a ON a.id = e.account_id
    WHERE e.transaction_id = tid AND e.amount < 0 AND a.kind <> 'system'
  LOOP
    PERFORM 1 FROM accounts WHERE id = debited FOR NO KEY UPDATE;
    IF (SELECT SUM(amount) FROM ledger_entries WHERE account_id = debited) < 0 THEN
      RAISE EXCEPTION 'account % would have a negative balance', debited
        USING ERRCODE = 'check_violation';
    END IF;
  END LOOP;
  RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER transactions_balanced AFTER INSERT ON transactions
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION check_ledger_transaction();
CREATE CONSTRAINT TRIGGER ledger_entries_balanced AFTER INSERT ON ledger_entries
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION check_ledger_transaction();
