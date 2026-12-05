-- sgl.query(ReadReading, one)
SELECT id, taken_at, local_at, taken_on, span, ident, amount, label, total, document FROM readings WHERE id = $1;
