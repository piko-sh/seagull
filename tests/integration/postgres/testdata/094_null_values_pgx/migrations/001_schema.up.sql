CREATE TABLE readings (
    id integer PRIMARY KEY,
    taken_at timestamptz,
    local_at timestamp,
    taken_on date,
    span interval,
    ident uuid,
    amount numeric(10, 3),
    label text,
    total bigint,
    document jsonb
);
