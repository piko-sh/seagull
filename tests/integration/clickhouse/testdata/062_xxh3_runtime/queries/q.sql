-- sgl.query(InsertPayload, exec)
INSERT INTO payloads (id, body) VALUES ({id:UInt64}, {body:String});

-- sgl.query(Hashes, many)
SELECT
    id,
    xxh3(body) AS hash64,
    xxh3_128(body) AS hash128
FROM payloads
ORDER BY id;
