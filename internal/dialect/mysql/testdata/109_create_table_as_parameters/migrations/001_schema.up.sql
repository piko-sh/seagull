CREATE TABLE items (
    id INT PRIMARY KEY,
    label VARCHAR(50) NOT NULL,
    price INT NOT NULL
);

CREATE TABLE items_archive (
    id INT PRIMARY KEY,
    label VARCHAR(50) NOT NULL,
    price INT NOT NULL
);
