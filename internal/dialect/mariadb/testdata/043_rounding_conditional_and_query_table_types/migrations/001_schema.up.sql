CREATE TABLE boats (
    id INT NOT NULL PRIMARY KEY,
    crew TINYINT UNSIGNED NOT NULL,
    length INT NOT NULL,
    beam FLOAT NOT NULL,
    berth INT,
    name VARCHAR(40) NOT NULL,
    launched DATETIME NOT NULL
);
CREATE TABLE boat_summaries AS
SELECT
    id,
    name,
    UPPER(name) AS loud_name,
    CONCAT(name, '!') AS hailed_name,
    CAST(name AS CHAR) AS cast_name,
    DATE_ADD(launched, INTERVAL 1 DAY) AS first_trip,
    length * 2 AS double_length,
    CEIL(beam) AS rounded_beam,
    IF(length > 10, length, id) AS size_band
FROM boats;
