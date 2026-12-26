-- sgl.query(name: Since, command: many)
SELECT id FROM visits_since($1);

-- sgl.query(name: By, command: many)
SELECT id FROM visits_by($1);

-- sgl.query(name: ByWithMost, command: many)
SELECT id FROM visits_by($1, most := $2);

-- sgl.query(name: ThroughAnotherMacro, command: many)
SELECT visitor FROM recent_visitors($1);

-- sgl.query(name: Echoed, command: many)
SELECT anything FROM echoed($1);

-- sgl.query(name: TestedForNull, command: many)
SELECT id FROM visits_maybe_by($1);

-- sgl.query(name: PassedOnByName, command: many)
SELECT id FROM visits_named($1);

-- sgl.query(name: ColumnAddedLater, command: many)
SELECT id FROM visits_deeper_than($1);
