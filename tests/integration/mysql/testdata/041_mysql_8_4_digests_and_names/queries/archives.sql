-- sgl.query(name: AddArchive, command: exec)
INSERT INTO archives (id, external, library) VALUES (?, ?, ?);

-- sgl.query(name: ListDigests, command: many)
SELECT id, external, library, MD5(external) AS md5_digest, SHA(external) AS sha_digest, SHA1(library) AS sha1_digest
FROM archives
ORDER BY id;

-- sgl.query(name: SwappedNames, command: many)
SELECT a.external AS library, a.library external
FROM archives a
WHERE a.external = ?
ORDER BY a.id;
