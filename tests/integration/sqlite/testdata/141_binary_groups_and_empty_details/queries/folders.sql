-- sgl.query(ListFolders, many, group_by: folders.digest)
-- sgl.embed(notes, from: n)
SELECT f.digest, f.name, n.title, n.body, n.id
FROM folders f
LEFT JOIN notes n ON n.folder = f.digest
ORDER BY f.name, n.id;

-- sgl.query(ListFolderTexts, many, group_by: folders.digest)
-- sgl.embed(notes, from: n)
SELECT f.digest, f.name, n.title, n.body
FROM folders f
LEFT JOIN notes n ON n.folder = f.digest
ORDER BY f.name, n.id;

-- sgl.query(ListNotes, many)
-- sgl.embed(notes, from: n)
SELECT f.name, n.title, n.id
FROM folders f
LEFT JOIN notes n ON n.folder = f.digest
ORDER BY f.name, n.id;

-- sgl.query(GetNote, one)
-- sgl.embed(notes, from: n)
SELECT f.name, n.title, n.body
FROM folders f
LEFT JOIN notes n ON n.folder = f.digest AND n.id = ?
WHERE f.name = ?;

-- sgl.query(ListRegions, many, group_by: parcels.region)
-- sgl.column(region, go_type: "string")
-- sgl.column(id, go_type: "io/fs.FileMode")
-- sgl.embed(stops, from: s)
SELECT p.region, s.id FROM parcels p JOIN stops s ON s.parcel = p.id ORDER BY s.id;

-- sgl.query(ListSeals, many, group_by: parcels.seal)
-- sgl.column(seal, go_type: "[]uint8")
-- sgl.embed(stops, from: s)
SELECT p.seal, s.id FROM parcels p JOIN stops s ON s.parcel = p.id ORDER BY s.id;
