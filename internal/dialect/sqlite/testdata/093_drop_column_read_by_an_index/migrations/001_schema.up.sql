CREATE TABLE accounts (id INTEGER PRIMARY KEY, email TEXT NOT NULL, closed INTEGER NOT NULL);

CREATE INDEX accounts_email_lower ON accounts (lower(email));

CREATE INDEX accounts_open ON accounts (id) WHERE closed = 0;
