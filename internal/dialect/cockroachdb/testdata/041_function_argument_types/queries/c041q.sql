-- sgl.query(name: SineOfInteger, command: many)
SELECT sin(count) AS value FROM readings;

-- sgl.query(name: SineOfSmallint, command: many)
SELECT sin(small) AS value FROM readings;

-- sgl.query(name: SineOfDecimal, command: many)
SELECT sin(amount) AS value FROM readings;

-- sgl.query(name: RootOfInteger, command: many)
SELECT sqrt(count) AS value FROM readings;

-- sgl.query(name: ExponentOfInteger, command: many)
SELECT exp(count) AS value FROM readings;

-- sgl.query(name: DegreesOfDecimal, command: many)
SELECT degrees(amount) AS value FROM readings;

-- sgl.query(name: RoundInteger, command: many)
SELECT round(count) AS value FROM readings;

-- sgl.query(name: PowerOfMixed, command: many)
SELECT pow(amount, count) AS value FROM readings;

-- sgl.query(name: ModOfMixed, command: many)
SELECT mod(amount, count) AS value FROM readings;

-- sgl.query(name: SineOfConstants, command: many)
SELECT sin(-1) AS a, sin(2 * 3) AS b, sin(ratio) AS c FROM readings;

-- sgl.query(name: TextSearchOfJSON, command: many)
SELECT to_tsvector(body) AS document FROM readings;

-- sgl.query(name: TrimBytes, command: many)
SELECT btrim(raw, raw) AS trimmed FROM readings;

-- sgl.query(name: BytesFunctions, command: many)
SELECT left(raw, 2) AS head, right(raw, 2) AS tail, strpos(raw, raw) AS place, sha1(raw) AS digest, to_tsvector(label) AS document, btrim(label) AS trimmed FROM readings;
