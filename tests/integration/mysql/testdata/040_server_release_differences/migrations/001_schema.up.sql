CREATE TABLE harbours (
    id INT NOT NULL PRIMARY KEY,
    name VARCHAR(40) NOT NULL
);

CREATE TABLE boats (
    id INT NOT NULL PRIMARY KEY,
    name VARCHAR(40) NOT NULL,
    harbour_id INT REFERENCES harbours (id),
    home_id INT REFERENCES harbours
);

CREATE TABLE catches (
    id INT NOT NULL PRIMARY KEY,
    region VARCHAR(20) NOT NULL,
    weight DECIMAL(10, 2) NOT NULL
);
