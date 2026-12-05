CREATE TABLE harbours (id INT PRIMARY KEY, name VARCHAR(40) NOT NULL);
CREATE TABLE boats (
    id INT PRIMARY KEY,
    harbour INT REFERENCES harbours (id) ON DELETE CASCADE,
    home INT REFERENCES harbours,
    label VARCHAR(40)
);
ALTER TABLE boats ADD COLUMN winter INT REFERENCES missing_harbours (id);
CREATE TABLE berths (
    id INT PRIMARY KEY,
    harbour INT,
    FOREIGN KEY (harbour) REFERENCES harbours (id)
);
