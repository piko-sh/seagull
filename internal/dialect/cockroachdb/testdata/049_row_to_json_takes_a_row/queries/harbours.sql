-- sgl.query(name: HarbourRows, command: many)
SELECT row_to_json(h) AS harbour FROM harbours AS h;

-- sgl.query(name: DerivedRows, command: many)
SELECT row_to_json(d) AS row FROM (SELECT id FROM harbours) AS d;

-- sgl.query(name: ScalarColumn, command: many)
SELECT row_to_json(id) AS row FROM harbours;

-- sgl.query(name: ScalarFunction, command: many)
SELECT row_to_json(f) AS row FROM harbour_ids() AS f;
