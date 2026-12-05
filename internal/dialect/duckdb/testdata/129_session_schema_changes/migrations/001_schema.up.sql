CREATE SCHEMA harbour;
CREATE TYPE harbour.tide AS ENUM ('low', 'high');

SET search_path = current_schema();
RESET search_path;
SET schema = 'harbour';
USE main trailing;
COMMENT ON TYPE tide IS 'Water level at the harbour';
CREATE TABLE readings (level tide NOT NULL);
COMMENT ON TYPE auxiliary.harbour.tide IS NULL;
