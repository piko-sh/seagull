-- sgl.query(name: SimilarDevices, command: many)
SELECT id, similarity(label, $1) AS score FROM devices WHERE label % $1;
