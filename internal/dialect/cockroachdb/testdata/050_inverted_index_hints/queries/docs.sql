-- sgl.query(name: ByBody, command: many)
SELECT id FROM docs@docs_body_idx WHERE body @> '{}';

-- sgl.query(name: ByUnnamedTags, command: many)
SELECT id FROM docs@{FORCE_INDEX=docs_tags_idx1};

-- sgl.query(name: ByUnnamedBody, command: many)
SELECT id FROM docs@docs_body_idx1;

-- sgl.query(name: ByMissing, command: many)
SELECT id FROM docs@docs_missing_idx;
