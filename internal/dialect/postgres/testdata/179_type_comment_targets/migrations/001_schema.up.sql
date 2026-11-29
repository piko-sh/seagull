CREATE SCHEMA reports;
CREATE TYPE reports.mood AS ENUM ('calm');
SET search_path TO reports, pg_catalog;
COMMENT ON TYPE mood IS 'The element';
COMMENT ON TYPE double precision IS 'A built-in scalar';
COMMENT ON TYPE integer[] IS 'A built-in array';
COMMENT ON TYPE reports.mood[] IS 'An enum array';
COMMENT ON TYPE mood[][] IS NULL;
COMMENT ON TYPE reports.external_type IS 'Provisioned outside these migrations';

COMMENT ON TYPE timestamp with time zone IS NULL;
COMMENT ON TYPE character varying IS NULL;
COMMENT ON TYPE integer ARRAY IS NULL;
COMMENT ON TYPE integer[3] IS NULL;
COMMENT ON TYPE integer[][] IS NULL;
COMMENT ON TYPE interval day to second IS NULL;
COMMENT ON TYPE numeric(10,2) IS NULL;
COMMENT ON TYPE timestamp(4) with time zone IS NULL;

COMMENT ON TYPE char varying IS NULL;
COMMENT ON TYPE nchar varying IS NULL;
COMMENT ON TYPE national char IS NULL;
COMMENT ON TYPE national character varying IS NULL;
