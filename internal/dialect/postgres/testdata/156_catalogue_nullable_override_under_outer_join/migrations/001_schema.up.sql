CREATE TABLE users (id bigint PRIMARY KEY);

-- sgl.column(profiles.email, nullable: false)
CREATE TABLE profiles (user_id bigint PRIMARY KEY REFERENCES users (id), email text);
