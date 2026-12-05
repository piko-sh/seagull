-- sgl.query(name: BoatDigests, command: many)
SELECT id, MD5(label) AS digest, SHA(label) AS short_digest, SHA1(label) AS long_digest, SHA2(label, 256) AS kept FROM boats;

-- sgl.query(name: ExternalBoats, command: many)
SELECT id AS external FROM boats;

-- sgl.query(name: LibraryBoats, command: many)
SELECT id AS `library` FROM boats;
