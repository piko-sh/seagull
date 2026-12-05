-- sgl.query(NamedElements, many)
SELECT id, untuple(named) FROM pairs;

-- sgl.query(AliasedNamedElements, many)
SELECT untuple(named) AS n FROM pairs;

-- sgl.query(AliasedPositionalElements, many)
SELECT untuple(plain) AS p FROM pairs;

-- sgl.query(BuiltTuple, many)
SELECT untuple((id, maybe)) AS t FROM pairs;
