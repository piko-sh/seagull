CREATE TABLE jobs (
    id INTEGER PRIMARY KEY,
    note TEXT
);

CREATE TABLE payloads (
    job_id INTEGER PRIMARY KEY,
    payload BLOB NOT NULL
);

INSERT INTO jobs (id, note) VALUES (1, 'full'), (2, NULL), (3, 'missing');
INSERT INTO payloads (job_id, payload) VALUES (1, x'0102'), (2, x'');
