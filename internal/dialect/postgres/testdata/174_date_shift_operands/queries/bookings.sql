-- sgl.query(name: ByInteger, command: many)
SELECT starts + nights AS ends, nights + starts AS also_ends, starts - extra AS earlier FROM bookings;

-- sgl.query(name: ByBigint, command: many)
SELECT starts + long_nights AS ends FROM bookings;

-- sgl.query(name: ByNumeric, command: many)
SELECT starts - fraction AS earlier FROM bookings;

-- sgl.query(name: ByFloat, command: many)
SELECT ratio + starts AS ends FROM bookings;

-- sgl.query(name: NumberLessDate, command: many)
SELECT nights - starts AS odd FROM bookings;
