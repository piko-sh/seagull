-- sgl.query(name: BoatDigests, command: many)
SELECT
    id,
    MD5(label) AS digest,
    SHA(label) AS short_digest,
    SHA1(label) AS long_digest,
    harbour
FROM boats;
