-- sgl.query(name: SensorTotals, command: many)
SELECT sensor, n FROM totals;

-- sgl.query(name: RecentReadings, command: many)
SELECT id, sensor FROM recent;
