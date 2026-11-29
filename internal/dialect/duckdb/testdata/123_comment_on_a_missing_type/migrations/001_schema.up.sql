CREATE TYPE mood AS ENUM ('calm', 'rough');
CREATE TYPE point AS STRUCT(x INTEGER, y INTEGER);
COMMENT ON TYPE mood IS 'Sea state';
COMMENT ON TYPE point IS 'A grid point';
COMMENT ON TYPE weather IS 'Missing';
COMMENT ON TYPE INTEGER IS 'Built in';
CREATE TABLE logs (id INTEGER PRIMARY KEY, state mood NOT NULL, at_point point);
