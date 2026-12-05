CREATE TABLE harbours (id INT PRIMARY KEY);
CREATE TABLE boats (
    id INT PRIMARY KEY,
    berth INT,
    length INT,
    CONSTRAINT zz_length CHECK (length > 5),
    CONSTRAINT aa_length CHECK (length < 90),
    CHECK (length <> 7),
    FOREIGN KEY (berth) REFERENCES harbours (id),
    CONSTRAINT boats_home FOREIGN KEY (berth) REFERENCES harbours (id)
);
CREATE TABLE barges LIKE boats;
ALTER TABLE barges ADD CHECK (length <> 3);
CREATE TABLE named_after_copy (x INT, CONSTRAINT barges_chk_1 CHECK (x > 0));
CREATE TABLE named_after_source (x INT, CONSTRAINT boats_chk_1 CHECK (x > 0));
CREATE TABLE reuses_dropped_key (x INT, CONSTRAINT barges_ibfk_1 FOREIGN KEY (x) REFERENCES harbours (id));
