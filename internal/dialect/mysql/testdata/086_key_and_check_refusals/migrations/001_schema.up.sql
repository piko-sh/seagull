CREATE TABLE gauges (low INT, high INT, level INT CHECK (level > 0), CHECK (low < high));
ALTER TABLE gauges RENAME COLUMN low TO minimum;
ALTER TABLE gauges CHANGE high maximum INT;
ALTER TABLE gauges RENAME COLUMN level TO reading;
ALTER TABLE gauges DROP COLUMN low;
CREATE TABLE inline_null_key (id INT NULL PRIMARY KEY);
CREATE TABLE table_null_key (id INT NULL, PRIMARY KEY (id));
CREATE TABLE keys_kept (id INT PRIMARY KEY, a INT UNIQUE, b INT, INDEX b_index (b));
ALTER TABLE keys_kept MODIFY id INT NULL;
CREATE TABLE twice_indexed (a INT, b INT, INDEX i (a), INDEX i (b));
CREATE INDEX b_index ON keys_kept (a);
ALTER TABLE keys_kept ADD INDEX a (b);
CREATE TABLE twice_unique (a INT, b INT, UNIQUE KEY k (a), UNIQUE KEY k (b));
CREATE TABLE twice_checked (a INT, b INT, CONSTRAINT twice_check CHECK (a > 0), CONSTRAINT twice_check CHECK (b > 0));
CREATE TABLE twice_referenced (a INT, b INT, CONSTRAINT twice_key FOREIGN KEY (a) REFERENCES keys_kept (id),
    CONSTRAINT twice_key FOREIGN KEY (b) REFERENCES keys_kept (id));
CREATE TABLE checked_later (a INT, b INT, CONSTRAINT later_check CHECK (a > 0), CONSTRAINT k UNIQUE (b));
ALTER TABLE checked_later ADD CONSTRAINT later_check CHECK (b > 0);
ALTER TABLE checked_later ADD CONSTRAINT k CHECK (b < 10);
