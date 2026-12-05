CREATE SCHEMA reports;
CREATE TYPE reports.int4 AS ENUM ('four');
SET search_path TO pg_catalog, reports;
COMMENT ON TYPE int4 IS 'The built-in';
COMMENT ON TYPE pg_catalog.int4 IS 'Qualified built-in';
COMMENT ON TYPE integer[] IS 'PostgreSQL array grammar';
COMMENT ON TYPE double precision IS 'PostgreSQL type phrase';

SET search_path TO reports;
COMMENT ON TYPE int4 IS 'Implicit built-in first';
COMMENT ON TYPE "int4" IS 'Quoted lower-case built-in first';
