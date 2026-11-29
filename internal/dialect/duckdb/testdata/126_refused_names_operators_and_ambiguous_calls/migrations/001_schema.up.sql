CREATE TABLE shifts (
    id INTEGER PRIMARY KEY,
    starts TIME NOT NULL,
    ends TIME NOT NULL,
    worked DATE NOT NULL,
    hours INTEGER NOT NULL,
    stamp STRUCT("at" TIMESTAMP),
    "at" INTEGER
);
