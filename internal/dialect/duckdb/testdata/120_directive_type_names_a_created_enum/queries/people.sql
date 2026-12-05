-- sgl.query(NotesAsMoods, many)
-- sgl.column(note_mood, type: mood)
-- sgl.column(note_moods, type: "mood[]")
SELECT id, note AS note_mood, [note] AS note_moods, last_note FROM people;

-- sgl.query(PeopleByNote, many)
-- $1 as sgl.param(note, type: mood)
SELECT id FROM people WHERE note = $1;
