CREATE TABLE parents (id INT PRIMARY KEY);
CREATE TABLE keyed (
    id INT PRIMARY KEY,
    a INT UNIQUE,
    b INT,
    c INT,
    d INT,
    e INT,
    KEY (b, c),
    KEY (b),
    FOREIGN KEY (c) REFERENCES parents (id),
    CONSTRAINT fk_named FOREIGN KEY (d) REFERENCES parents (id),
    CONSTRAINT uq_named UNIQUE (e)
);
CREATE INDEX idx_later ON keyed (e);
CREATE VIEW keyed_view AS SELECT id, b FROM keyed;
