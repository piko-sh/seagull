-- sgl.query(name: ProcedureInFrom, command: many)
SELECT * FROM reset_scores();

-- sgl.query(name: ProcedureInSelect, command: many)
SELECT reset_scores();

-- sgl.query(name: CallFunction, command: exec)
CALL top_score();

-- sgl.query(name: CallProcedure, command: exec)
CALL reset_scores();

-- sgl.query(name: SelectFunction, command: one)
SELECT top_score() AS best;
