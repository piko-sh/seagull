-- sgl.query(name: DoubledCommaInRow, command: exec)
INSERT INTO c VALUES (1,, 'x');

-- sgl.query(name: DoubledCommaInSecondRow, command: exec)
INSERT INTO c VALUES (1, 'x'), (2,, 'y');

-- sgl.query(name: DoubledCommaBeforeParameter, command: exec)
INSERT INTO c (id, v) VALUES (?,, ?);

-- sgl.query(name: TrailingCommaInRow, command: exec)
INSERT INTO c (id, v) VALUES (?, ?,);

-- sgl.query(name: AdjacentOperands, command: exec)
INSERT INTO c VALUES (1 'x');

-- sgl.query(name: AdjacentOperandsInSecondRow, command: exec)
INSERT INTO c VALUES (1, 'x'), (2 'y');

-- sgl.query(name: AdjacentParameters, command: exec)
INSERT INTO c (id, v) VALUES (? ?);

-- sgl.query(name: EmptyRow, command: exec)
INSERT INTO c VALUES ();

-- sgl.query(name: ShortRowWithoutList, command: exec)
INSERT INTO c VALUES (1);

-- sgl.query(name: ShortRowAgainstList, command: exec)
INSERT INTO c (id, v) VALUES (1);

-- sgl.query(name: ShortSelectWithoutList, command: exec)
INSERT INTO c SELECT 1;

-- sgl.query(name: ShortSelectAgainstList, command: exec)
INSERT INTO c (id, v) SELECT 1;

-- sgl.query(name: DefaultWithoutValues, command: exec)
INSERT INTO c DEFAULT;

-- sgl.query(name: ColumnListBeforeDefaultValues, command: exec)
INSERT INTO c (id, v) DEFAULT VALUES;

-- sgl.query(name: UpsertAfterDefaultValues, command: exec)
INSERT INTO c DEFAULT VALUES ON CONFLICT DO NOTHING;

-- sgl.query(name: UpsertAfterSelectFromWithoutWhere, command: exec)
INSERT INTO c WITH x AS (SELECT a.id, a.v FROM a) SELECT x.id, x.v FROM x ON CONFLICT (id) DO NOTHING;

-- sgl.query(name: UpsertAfterSelectFromWithoutWhereNoTarget, command: exec)
INSERT INTO c SELECT a.id, a.v FROM a ON CONFLICT DO NOTHING;

-- sgl.query(name: TokenAfterUpsertAssignment, command: exec)
INSERT INTO c AS z (id, v) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET v = z.v || excluded.v garbage;

-- sgl.query(name: ParenthesisAfterUpsertAssignment, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET v = (SELECT a.v FROM a WHERE a.id = excluded.id) (;

-- sgl.query(name: AsAfterUpsertAssignment, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET v = excluded.v AS;

-- sgl.query(name: UpsertAssignmentWithoutColumn, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET = excluded.v WHERE excluded.id IN (SELECT k.id FROM k);

-- sgl.query(name: UpsertAssignmentAfterWord, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET z v = excluded.v WHERE excluded.id IN (SELECT k.id FROM k);

-- sgl.query(name: UpsertAssignmentAfterAlias, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET AS z v = excluded.v;

-- sgl.query(name: UpsertAssignmentWithoutOperator, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET v = excluded.v excluded.id IN (SELECT k.id FROM k);

-- sgl.query(name: UnknownConflictTarget, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON CONFLICT (nope) DO NOTHING;

-- sgl.query(name: BareUpdateAlias, command: exec)
UPDATE c z SET v = ? WHERE z.id IN (SELECT k.id FROM k);

-- sgl.query(name: BareDeleteAlias, command: exec)
DELETE FROM c z WHERE z.id IN (SELECT k.id FROM k);

-- sgl.query(name: TrailingAsAfterTable, command: exec)
INSERT INTO c WITH x AS (SELECT a.id, a.v FROM a) SELECT x.id, x.v FROM x AS;

-- sgl.query(name: TrailingAsAfterSelectTable, command: many)
SELECT a.id FROM a AS;

-- sgl.query(name: ValidRows, command: exec)
INSERT INTO c VALUES (1, 'x'), (2, 'y');

-- sgl.query(name: ValidParameterRow, command: exec)
INSERT INTO c (id, v) VALUES (?, ? || 'x');

-- sgl.query(name: ValidExpressionRow, command: exec)
INSERT INTO c (id, v) VALUES ((1 + 2), lower('X'));

-- sgl.query(name: ValidDefaultValues, command: exec)
INSERT INTO c DEFAULT VALUES;

-- sgl.query(name: ValidSelectWidth, command: exec)
INSERT INTO c SELECT a.id, a.v FROM a;

-- sgl.query(name: ValidStarSelect, command: exec)
INSERT INTO c SELECT * FROM a;

-- sgl.query(name: ValidUpsertAfterJoin, command: exec)
INSERT INTO c SELECT a.id, a.v FROM a JOIN b ON b.a_id = a.id ON CONFLICT (id) DO NOTHING;

-- sgl.query(name: ValidUpsertAfterWhere, command: exec)
INSERT INTO c (id, v) WITH x AS (SELECT a.id, a.v FROM a) SELECT x.id, x.v FROM x WHERE true ON CONFLICT (id) DO UPDATE SET v = excluded.v WHERE excluded.id IN (SELECT k.id FROM k);

-- sgl.query(name: ValidUpsertUpdate, command: many)
INSERT INTO c AS z (id, v) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET v = z.v || excluded.v, id = excluded.id WHERE z.id > 0 RETURNING id, v;

-- sgl.query(name: ValidUpdateAlias, command: exec)
UPDATE c AS z SET v = ? WHERE z.id IN (SELECT k.id FROM k);

-- sgl.query(name: ValidDeleteAlias, command: exec)
DELETE FROM c AS z WHERE z.id IN (SELECT k.id FROM k);
