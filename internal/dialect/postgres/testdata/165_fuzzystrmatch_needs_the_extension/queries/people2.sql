-- sgl.query(name: Matches, command: many)
SELECT id, levenshtein(surname, 'smith') AS distance, soundex(surname) AS sound FROM people;
