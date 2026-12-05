-- sgl.query(name: ReadAttributes, command: many)
SELECT
    id,
    akeys(attributes) AS attribute_keys,
    avals(attributes) AS attribute_values,
    hstore_to_array(attributes) AS flattened,
    hstore_to_matrix(attributes) AS pairs
FROM settings;

-- sgl.query(name: ReadKeys, command: many)
SELECT skeys(attributes) AS attribute_key FROM settings;

-- sgl.query(name: ReadValues, command: many)
SELECT svals(attributes) AS attribute_value FROM settings;
