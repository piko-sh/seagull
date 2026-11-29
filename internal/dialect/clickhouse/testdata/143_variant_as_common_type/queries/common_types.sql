-- sgl.query(IfOverInt64AndFloat32, one)
SELECT if(i8 > f4, i8, f4) AS v FROM nums;

-- sgl.query(MultiIfOverInt64AndFloat32, one)
SELECT multiIf(i8 > 1, i8, i8 > 2, u8, f4) AS v FROM nums;

-- sgl.query(IfOverUInt64AndInt64, one)
SELECT if(u8 > i8, u8, i8) AS v FROM nums;

-- sgl.query(UnionOverInt64AndFloat32, many)
SELECT i8 AS v FROM nums UNION ALL SELECT f4 FROM nums;

-- sgl.query(IfOverInt32AndFloat32, one)
SELECT if(i4 > f4, i4, f4) AS v FROM nums;

-- sgl.query(CoalesceOverInt64AndFloat32, one)
SELECT coalesce(i8, f4) AS v FROM nums;
