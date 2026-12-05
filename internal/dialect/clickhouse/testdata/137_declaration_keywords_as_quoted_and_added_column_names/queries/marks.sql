-- sgl.query(name: QuotedMarks, command: many)
SELECT id, `index`, `constraint`, `projection` FROM marks;

-- sgl.query(name: AddedMarks, command: many)
SELECT id, index, constraint, projection FROM added;
