CREATE TABLE readings (
    id bigint PRIMARY KEY,
    small smallint NOT NULL,
    count integer NOT NULL,
    total bigint NOT NULL,
    ratio double precision NOT NULL,
    narrow real NOT NULL,
    amount numeric NOT NULL,
    label text NOT NULL,
    flags bit(8) NOT NULL
);
