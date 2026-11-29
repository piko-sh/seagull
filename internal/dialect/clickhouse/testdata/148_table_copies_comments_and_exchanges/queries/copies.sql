-- sgl.query(StagedRows, many)
SELECT id, label, score FROM staged;

-- sgl.query(MemoryRows, many)
SELECT id, note FROM events_memory;

-- sgl.query(CopyRows, many)
SELECT one FROM events_copy;

-- sgl.query(ViewRows, many)
SELECT id, label FROM staged_view;
