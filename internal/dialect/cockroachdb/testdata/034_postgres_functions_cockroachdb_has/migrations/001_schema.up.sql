CREATE TABLE readings (
    id INT8 PRIMARY KEY,
    amount DECIMAL NOT NULL,
    ratio FLOAT8 NOT NULL,
    small INT4 NOT NULL,
    doc JSONB NOT NULL,
    day_text STRING NOT NULL
);
