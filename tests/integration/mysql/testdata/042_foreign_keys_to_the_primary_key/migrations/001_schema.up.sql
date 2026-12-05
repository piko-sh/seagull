CREATE TABLE harbours (
    id INT NOT NULL PRIMARY KEY,
    name VARCHAR(40) NOT NULL
);

CREATE TABLE berths (
    id INT NOT NULL PRIMARY KEY,
    harbour_id INT NOT NULL,
    FOREIGN KEY (harbour_id) REFERENCES harbours
);
