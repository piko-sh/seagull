-- sgl.query(name: HarbourRows, command: many)
SELECT row_to_json(h) AS harbour, row_to_json(h, true) AS pretty FROM harbours AS h;

-- sgl.query(name: DerivedRows, command: many)
SELECT row_to_json(d) AS row FROM (SELECT id FROM harbours) AS d;

-- sgl.query(name: ScalarColumn, command: many)
SELECT row_to_json(id) AS row FROM harbours;

-- sgl.query(name: ScalarFunction, command: many)
SELECT row_to_json(f) AS row FROM harbour_ids() AS f;

-- sgl.query(name: CompositeFunction, command: many)
SELECT row_to_json(b) AS buoy, b.height FROM harbour_buoys() AS b;

-- sgl.query(name: CallerDefinedRecord, command: many)
SELECT row_to_json(r) AS reading FROM json_to_recordset('[{"height":17}]') AS r(height integer);

-- sgl.query(name: UnnestedComposites, command: many)
SELECT row_to_json(r) AS reading, r.height FROM unnest(ARRAY[ROW(17)::buoy]) AS r;

-- sgl.query(name: PopulatedComposites, command: many)
SELECT row_to_json(r) AS reading, r.height FROM json_populate_recordset(NULL::buoy, '[{"height":17}]') AS r;
