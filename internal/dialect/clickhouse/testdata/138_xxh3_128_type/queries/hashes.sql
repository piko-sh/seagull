-- sgl.query(name: Hashes, command: many)
SELECT id, xxh3(body) AS hash64, xxh3_128(body) AS hash128, xxh3_128(note) AS note_hash128 FROM payloads;
