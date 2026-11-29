CREATE TABLE harbours (id int PRIMARY KEY, code int UNIQUE);
CREATE TABLE boats (id int PRIMARY KEY, harbour int REFERENCES harbours (id), parent int REFERENCES boats (id));
CREATE TABLE crews (boat int REFERENCES ships (id));
CREATE TABLE berths (harbour int, FOREIGN KEY (harbour) REFERENCES harbours (name));
CREATE TABLE moorings (harbour int);
ALTER TABLE moorings ADD FOREIGN KEY (harbour) REFERENCES docks (id);
ALTER TABLE moorings ADD FOREIGN KEY (harbour) REFERENCES harbours (code);
