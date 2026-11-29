-- sgl.query(name: ListProfileEmails, command: many)
SELECT user_id, email FROM profiles;

-- sgl.query(name: ListUsersWithEmails, command: many)
SELECT users.id, profiles.email FROM users LEFT JOIN profiles ON profiles.user_id = users.id;
