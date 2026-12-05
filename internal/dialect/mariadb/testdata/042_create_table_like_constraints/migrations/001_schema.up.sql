CREATE TABLE harbours (id INT PRIMARY KEY);
CREATE TABLE boats (
    id INT PRIMARY KEY,
    berth INT,
    length INT CHECK (length > 0),
    CONSTRAINT aa_length CHECK (length < 90),
    CHECK (length <> 7),
    FOREIGN KEY (berth) REFERENCES harbours (id),
    CONSTRAINT boats_home FOREIGN KEY (berth) REFERENCES harbours (id)
);
CREATE TABLE barges LIKE boats;
ALTER TABLE barges DROP CONSTRAINT CONSTRAINT_1;
ALTER TABLE barges DROP CONSTRAINT aa_length;
CREATE TABLE tugs LIKE boats;
