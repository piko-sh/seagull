// Copyright 2026 PolitePixels Limited
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// This project stands against fascism, authoritarianism, and all forms of
// oppression. We built this to empower people, not to enable those who would
// strip others of their rights and dignity.

package facade_test

const postgresRuntimeSchema = `CREATE TABLE users (id BIGINT NOT NULL, name TEXT NOT NULL, age INTEGER NOT NULL);
CREATE TABLE custom_values (id BIGINT NOT NULL);
CREATE TABLE orders (id BIGINT NOT NULL, customer TEXT NOT NULL, total INTEGER NOT NULL);
CREATE TABLE order_items (id BIGINT NOT NULL, order_id BIGINT NOT NULL, product TEXT NOT NULL, quantity INTEGER NOT NULL);
CREATE TABLE profiles (id BIGINT NOT NULL, nickname TEXT, score INTEGER);
CREATE TABLE documents (id BIGINT NOT NULL, body JSONB NOT NULL);`

const postgresRuntimeQueries = `-- sgl.query(PageUsers, many)
SELECT id, name, age FROM users ORDER BY id LIMIT $1;
-- sgl.query(ListUsers, many)
SELECT id, name, age FROM users;
-- sgl.query(StreamUsers, stream)
SELECT id, name, age FROM users;
-- sgl.query(SearchUsers, many, dynamic: runtime)
SELECT id, name, age FROM users;
-- sgl.query(GetUser, one)
SELECT id, name, age FROM users WHERE id = $1;
-- sgl.query(DeleteUser, exec)
DELETE FROM users WHERE id = $1;
-- sgl.query(CopyUsers, copyfrom)
INSERT INTO users(id, name, age) VALUES ($1, $2, $3);
-- sgl.query(BatchUsers, batch)
INSERT INTO users(id, name, age) VALUES ($1, $2, $3);
-- sgl.query(ListCustom, many)
SELECT id FROM custom_values;
-- sgl.query(name: ListOrdersWithItems, command: many, group_by: orders.id)
-- sgl.embed(orders, from: o)
-- sgl.embed(order_items, from: i)
SELECT o.id, o.customer, o.total, i.id, i.product, i.quantity FROM orders o LEFT JOIN order_items i ON i.order_id = o.id;
-- sgl.query(ListOrderRows, many)
-- sgl.embed(orders, from: o)
-- sgl.embed(order_items, from: i)
SELECT o.id, o.customer, o.total, i.id, i.product, i.quantity FROM orders o LEFT JOIN order_items i ON i.order_id = o.id;
-- sgl.query(StreamOrderRows, stream)
-- sgl.embed(orders, from: o)
-- sgl.embed(order_items, from: i)
SELECT o.id, o.customer, o.total, i.id, i.product, i.quantity FROM orders o LEFT JOIN order_items i ON i.order_id = o.id;
-- sgl.query(ListFirstUsers, many)
SELECT id, name, age FROM users ORDER BY id LIMIT 10;
-- sgl.query(ListUsersByIDs, many)
-- $1 as sgl.param(ids, kind: slice)
SELECT id, name, age FROM users WHERE id IN ($1) ORDER BY id;
-- sgl.query(ListProfiles, many)
SELECT id, nickname, score FROM profiles ORDER BY id;
-- sgl.query(ListDocuments, many)
SELECT id, body FROM documents ORDER BY id;
`

const mysqlRuntimeSchema = `CREATE TABLE users (id BIGINT NOT NULL PRIMARY KEY, name VARCHAR(64) NOT NULL, age INTEGER NOT NULL);
CREATE TABLE imported_users (id BIGINT NOT NULL, name VARCHAR(64) NOT NULL, age INTEGER NOT NULL);
CREATE TABLE profiles (id BIGINT NOT NULL PRIMARY KEY, nickname VARCHAR(64), score INTEGER);
CREATE TABLE documents (id BIGINT NOT NULL PRIMARY KEY, body JSON NOT NULL);
CREATE TABLE orders (id BIGINT NOT NULL PRIMARY KEY, customer VARCHAR(64) NOT NULL, total INTEGER NOT NULL);
CREATE TABLE order_items (id BIGINT NOT NULL PRIMARY KEY, order_id BIGINT NOT NULL, product VARCHAR(64) NOT NULL, quantity INTEGER NOT NULL);`

const questionMarkRuntimeQueries = `-- sgl.query(GetUser, one)
SELECT id, name, age FROM users WHERE id = ?;
-- sgl.query(ListUsers, many)
SELECT id, name, age FROM users ORDER BY id;
-- sgl.query(ListFirstUsers, many)
SELECT id, name, age FROM users ORDER BY id LIMIT 10;
-- sgl.query(ListUsersByIDs, many)
-- ?1 as sgl.param(ids, kind: slice)
SELECT id, name, age FROM users WHERE id IN (?1) ORDER BY id;
-- sgl.query(SearchUsers, many, dynamic: runtime)
SELECT id, name, age FROM users;
-- sgl.query(BatchUsers, batch)
INSERT INTO imported_users (id, name, age) VALUES (?, ?, ?);
-- sgl.query(ListProfiles, many)
SELECT id, nickname, score FROM profiles ORDER BY id;
-- sgl.query(ListDocuments, many)
SELECT id, body FROM documents ORDER BY id;
-- sgl.query(name: ListOrdersWithItems, command: many, group_by: orders.id)
-- sgl.embed(orders, from: o)
-- sgl.embed(order_items, from: i)
SELECT o.id, o.customer, o.total, i.id, i.product, i.quantity FROM orders o LEFT JOIN order_items i ON i.order_id = o.id ORDER BY o.id, i.id;
`

const sqliteRuntimeSchema = `CREATE TABLE users (id INTEGER NOT NULL PRIMARY KEY, name TEXT NOT NULL, age INTEGER NOT NULL);
CREATE TABLE imported_users (id INTEGER NOT NULL, name TEXT NOT NULL, age INTEGER NOT NULL);
CREATE TABLE profiles (id INTEGER NOT NULL PRIMARY KEY, nickname TEXT, score INTEGER);
CREATE TABLE documents (id INTEGER NOT NULL PRIMARY KEY, body JSON NOT NULL);
CREATE TABLE orders (id INTEGER NOT NULL PRIMARY KEY, customer TEXT NOT NULL, total INTEGER NOT NULL);
CREATE TABLE order_items (id INTEGER NOT NULL PRIMARY KEY, order_id INTEGER NOT NULL, product TEXT NOT NULL, quantity INTEGER NOT NULL);`

const duckDBRuntimeSchema = `CREATE TABLE users (id BIGINT PRIMARY KEY, name VARCHAR NOT NULL, age INTEGER NOT NULL);
CREATE TABLE imported_users (id BIGINT NOT NULL, name VARCHAR NOT NULL, age INTEGER NOT NULL);
CREATE TABLE profiles (id BIGINT PRIMARY KEY, nickname VARCHAR, score INTEGER);
CREATE TABLE documents (id BIGINT PRIMARY KEY, body JSON NOT NULL);
CREATE TABLE nested (id BIGINT PRIMARY KEY, tags VARCHAR[] NOT NULL, attributes MAP(VARCHAR, INTEGER) NOT NULL, point STRUCT(x DOUBLE, y DOUBLE) NOT NULL);
CREATE TABLE orders (id BIGINT PRIMARY KEY, customer VARCHAR NOT NULL, total INTEGER NOT NULL);
CREATE TABLE order_items (id BIGINT PRIMARY KEY, order_id BIGINT NOT NULL, product VARCHAR NOT NULL, quantity INTEGER NOT NULL);`

const duckDBRuntimeQueries = `-- sgl.query(GetUser, one)
SELECT id, name, age FROM users WHERE id = $1;
-- sgl.query(ListUsers, many)
SELECT id, name, age FROM users ORDER BY id;
-- sgl.query(ListFirstUsers, many)
SELECT id, name, age FROM users ORDER BY id LIMIT 10;
-- sgl.query(ListUsersByIDs, many)
-- $1 as sgl.param(ids, kind: slice)
SELECT id, name, age FROM users WHERE id IN ($1) ORDER BY id;
-- sgl.query(SearchUsers, many, dynamic: runtime)
SELECT id, name, age FROM users;
-- sgl.query(BatchUsers, batch)
INSERT INTO imported_users (id, name, age) VALUES ($1, $2, $3);
-- sgl.query(ListProfiles, many)
SELECT id, nickname, score FROM profiles ORDER BY id;
-- sgl.query(ListDocuments, many)
SELECT id, body FROM documents ORDER BY id;
-- sgl.query(ListNested, many)
SELECT id, tags, attributes, point FROM nested ORDER BY id;
-- sgl.query(name: ListOrdersWithItems, command: many, group_by: orders.id)
-- sgl.embed(orders, from: o)
-- sgl.embed(order_items, from: i)
SELECT o.id, o.customer, o.total, i.id, i.product, i.quantity FROM orders o LEFT JOIN order_items i ON i.order_id = o.id ORDER BY o.id, i.id;
`

const clickHouseRuntimeSchema = `CREATE TABLE users (id Int64, name String, age Int32) ENGINE = MergeTree() ORDER BY id;
CREATE TABLE imported_users (id Int64, name String, age Int32) ENGINE = MergeTree() ORDER BY id;
CREATE TABLE profiles (id Int64, nickname Nullable(String), score Nullable(Int32)) ENGINE = MergeTree() ORDER BY id;
CREATE TABLE documents (id Int64, body JSON) ENGINE = MergeTree() ORDER BY id;
CREATE TABLE collections (id Int64, tags Array(String), attributes Map(String, Int32)) ENGINE = MergeTree() ORDER BY id;
CREATE TABLE orders (id Int64, customer String, total Int32) ENGINE = MergeTree() ORDER BY id;
CREATE TABLE order_items (id Int64, order_id Int64, product String, quantity Int32) ENGINE = MergeTree() ORDER BY id;`

const clickHouseRuntimeQueries = `-- sgl.query(GetUser, one)
SELECT id, name, age FROM users WHERE id = {id:Int64};
-- sgl.query(ListUsers, many)
SELECT id, name, age FROM users ORDER BY id;
-- sgl.query(ListFirstUsers, many)
SELECT id, name, age FROM users ORDER BY id LIMIT 10;
-- sgl.query(ListUsersByIDs, many)
SELECT id, name, age FROM users WHERE id IN {ids:Array(Int64)} ORDER BY id;
-- sgl.query(SearchUsers, many, dynamic: runtime)
SELECT id, name, age FROM users;
-- sgl.query(BatchUsers, batch)
INSERT INTO imported_users (id, name, age) VALUES ({id:Int64}, {name:String}, {age:Int32});
-- sgl.query(ListProfiles, many)
SELECT id, nickname, score FROM profiles ORDER BY id;
-- sgl.query(ListDocuments, many)
SELECT id, body FROM documents ORDER BY id;
-- sgl.query(ListCollections, many)
SELECT id, tags, attributes FROM collections ORDER BY id;
-- sgl.query(name: ListOrdersWithItems, command: many, group_by: orders.id)
-- sgl.embed(orders, from: o)
-- sgl.embed(order_items, from: i)
SELECT o.id, o.customer, o.total, i.id, i.product, i.quantity FROM orders o LEFT JOIN order_items i ON i.order_id = o.id ORDER BY o.id, i.id;
`
