-- sgl.query(name: ListItems, command: many)
TABLE items z;

-- sgl.query(name: ListItemsByKeywordAlias, command: many)
TABLE items settings ORDER BY 1;

-- sgl.query(name: ArchiveItems, command: exec)
INSERT INTO archived TABLE items garbage;

-- sgl.query(name: CopyItems, command: exec)
CREATE TABLE copied AS TABLE items z;

-- sgl.query(name: ListBothItems, command: many)
TABLE items UNION TABLE archived z;
