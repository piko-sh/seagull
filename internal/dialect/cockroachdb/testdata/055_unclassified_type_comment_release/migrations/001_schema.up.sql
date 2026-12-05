CREATE SCHEMA reports;
CREATE TABLE reports.records (id INT PRIMARY KEY);
CREATE DOMAIN reports.positive AS INT;
COMMENT ON TYPE reports.records IS 'A table record';
COMMENT ON TYPE reports.positive IS 'A domain';
