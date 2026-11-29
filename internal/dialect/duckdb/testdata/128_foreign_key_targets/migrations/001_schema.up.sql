CREATE TABLE harbours (id INTEGER PRIMARY KEY);
CREATE TABLE boats (id INTEGER PRIMARY KEY, harbour INTEGER, FOREIGN KEY (harbour) REFERENCES harbours (id));
CREATE TABLE crews (boat INTEGER, FOREIGN KEY (boat) REFERENCES ships (id));
CREATE TABLE berths (harbour INTEGER, FOREIGN KEY (harbour) REFERENCES harbours (name));
