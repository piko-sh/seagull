-- sgl.query(name: CopyJoined, command: exec)
INSERT INTO c SELECT a.id, a.v FROM a JOIN b p ON p.a_id = a.id;

-- sgl.query(name: CopyJoinedCommonTable, command: exec)
INSERT INTO c WITH x AS (SELECT id, v FROM a) SELECT x.id, x.v FROM x JOIN b ON b.a_id = x.id;

-- sgl.query(name: CopyJoinedThenUpsert, command: exec)
INSERT INTO c SELECT a.id, a.v FROM a JOIN b ON b.a_id = a.id WHERE true ON CONFLICT DO NOTHING;
