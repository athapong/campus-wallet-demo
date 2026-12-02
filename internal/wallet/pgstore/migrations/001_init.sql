CREATE TABLE accounts (
  id           text   PRIMARY KEY,
  kind         text   NOT NULL CHECK (kind IN ('user', 'merchant', 'biller')),
  display_name text   NOT NULL,
  balance      bigint NOT NULL DEFAULT 0 CHECK (balance >= 0)
);

CREATE TABLE ledger_entries (
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  transaction_id  uuid        NOT NULL,
  account_id      text        NOT NULL REFERENCES accounts (id),
  type            text        NOT NULL CHECK (type IN ('topup', 'transfer_in', 'transfer_out', 'payment')),
  amount          bigint      NOT NULL CHECK (amount <> 0),
  counterparty_id text        REFERENCES accounts (id),
  created_at      timestamptz NOT NULL,
  UNIQUE (transaction_id, account_id),
  CHECK (type <> 'topup' OR amount > 0),
  CHECK (type <> 'transfer_in' OR amount > 0),
  CHECK (type <> 'transfer_out' OR amount < 0),
  CHECK ((type = 'topup') = (counterparty_id IS NULL))
);
CREATE INDEX ledger_entries_history ON ledger_entries (account_id, created_at DESC, id DESC);

CREATE TABLE idempotency_records (
  user_id         text        NOT NULL REFERENCES accounts (id),
  key             text        NOT NULL CHECK (length(key) BETWEEN 1 AND 255),
  operation       text        NOT NULL CHECK (operation IN ('topup', 'transfer', 'payment')),
  counterparty_id text        REFERENCES accounts (id),
  amount          bigint      NOT NULL CHECK (amount > 0),
  transaction_id  uuid        NOT NULL,
  balance         bigint      NOT NULL CHECK (balance >= 0),
  created_at      timestamptz NOT NULL,
  PRIMARY KEY (user_id, key)
);
