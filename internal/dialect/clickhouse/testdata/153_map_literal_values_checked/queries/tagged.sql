-- sgl.query(TextKeysIntegerValues, exec)
INSERT INTO tagged (id, tags) VALUES (1, {'a': 1, 'b': -2});

-- sgl.query(EmptyAndNullValues, exec)
INSERT INTO tagged (id, tags, named) VALUES (2, {}, {1: NULL, 2: 'x'});

-- sgl.query(ArrayValues, exec)
INSERT INTO tagged (id, weights) VALUES (3, {'w': [1, 2.5]});

-- sgl.query(EveryColumn, exec)
INSERT INTO tagged VALUES (4, {'a': 1}, {'w': []}, {7: 'seven'}, {true: FALSE});

-- sgl.query(IntegerKey, exec)
INSERT INTO tagged (id, tags) VALUES (5, {1: 2});

-- sgl.query(TextValue, exec)
INSERT INTO tagged (id, tags) VALUES (6, {'a': '5'});

-- sgl.query(FloatValue, exec)
INSERT INTO tagged (id, tags) VALUES (7, {'a': 1.5});

-- sgl.query(ExpressionValue, exec)
INSERT INTO tagged (id, tags) VALUES (8, {'a': 1 + 1});

-- sgl.query(TextInArray, exec)
INSERT INTO tagged (id, weights) VALUES (9, {'w': ['x']});
