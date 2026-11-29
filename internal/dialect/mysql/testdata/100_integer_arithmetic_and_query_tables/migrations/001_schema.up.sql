CREATE TABLE readings (
    id INT PRIMARY KEY,
    small TINYINT NOT NULL,
    counter INT UNSIGNED NOT NULL,
    level INT,
    amount DECIMAL(30, 2) NOT NULL,
    price DECIMAL(10, 2) NOT NULL,
    taken_on DATE NOT NULL,
    label VARCHAR(20) NOT NULL
);
CREATE TABLE reading_copies AS
SELECT id, small, level, 1 AS one, COALESCE(level, 0) AS level_or_zero, label, level + 1 AS next_level
FROM readings;
