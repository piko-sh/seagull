CREATE TABLE readings (
    id INT PRIMARY KEY,
    fine DECIMAL(65, 38) NOT NULL,
    flags BIT(0),
    short_year YEAR(2),
    label VARCHAR(0)
);
