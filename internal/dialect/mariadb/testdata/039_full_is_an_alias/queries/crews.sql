-- sgl.query(name: CrewsByAliasFull, command: many)
SELECT full.name, crews.member FROM boats full JOIN crews ON full.id = crews.boat_id;

-- sgl.query(name: FullOuterJoin, command: many)
SELECT boats.name, crews.member FROM boats FULL OUTER JOIN crews ON boats.id = crews.boat_id;

-- sgl.query(name: FullAfterAnAlias, command: many)
SELECT b.name, crews.member FROM boats AS b FULL JOIN crews ON b.id = crews.boat_id;
