CREATE TABLE schedules (
    id BIGINT PRIMARY KEY,
    due_on DATE NOT NULL,
    due_at DATETIME NOT NULL,
    opens TIME NOT NULL,
    span_days INT NOT NULL
);
