CREATE SCHEMA reports;
CREATE TYPE reports.int4 AS ENUM ('four');
CREATE TYPE reports."Int4" AS ENUM ('four');
SET search_path TO reports, pg_catalog;
COMMENT ON TYPE int4 IS 'Visible user type';
COMMENT ON TYPE "Int4" IS 'Quoted user type';
COMMENT ON TYPE reports.int4 IS 'Qualified user type';
COMMENT ON TYPE reports.external_type IS 'Provisioned outside these migrations';

SET search_path TO pg_catalog, reports;
COMMENT ON TYPE "Int4" IS 'Case-sensitive name';
SET search_path TO reports;
COMMENT ON TYPE "Int4" IS 'Visible even with implicit system schema';
