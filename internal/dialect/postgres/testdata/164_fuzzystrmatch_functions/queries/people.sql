-- sgl.query(name: Matches, command: many)
SELECT id,
       levenshtein(surname, $1) AS distance,
       levenshtein(surname, 'smith', 1, 2, 3) AS weighted_distance,
       levenshtein_less_equal(surname, 'smith', 2) AS bounded_distance,
       soundex(surname) AS sound,
       difference(surname, 'smith') AS likeness,
       metaphone(surname, 4) AS metaphone_code,
       dmetaphone(surname) AS primary_code,
       dmetaphone_alt(surname) AS alternative_code,
       daitch_mokotoff(surname) AS soundex_codes
FROM people;
