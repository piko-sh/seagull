CREATE TABLE readings (
    id INT8 PRIMARY KEY,
    small INT2 NOT NULL,
    count INT4 NOT NULL,
    total INT8 NOT NULL,
    ratio FLOAT8 NOT NULL,
    narrow FLOAT4 NOT NULL,
    amount DECIMAL NOT NULL,
    label STRING NOT NULL,
    flags VARBIT NOT NULL,
    taken TIMESTAMPTZ NOT NULL
);
