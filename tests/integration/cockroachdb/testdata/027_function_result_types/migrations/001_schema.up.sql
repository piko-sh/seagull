CREATE TABLE readings (
    id INT8 PRIMARY KEY,
    small INT2 NOT NULL,
    total INT8 NOT NULL,
    narrow FLOAT4 NOT NULL,
    label STRING NOT NULL,
    taken TIMESTAMPTZ NOT NULL
);
