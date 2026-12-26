---
title: Tag, document and mock generated code
description: Generate an interface of the query methods, struct tags, JSON tag styles,
  empty slices for no rows, rows read into a table's model or a shared struct, and doc
  comments from the SQL.
section: How-to guides
subsection: Results
order: 490
---

# Tag, document and mock generated code

Several optional settings, all off by default, shape the generated API to fit its callers. They expose an interface for tests, add field tags, share row types and carry SQL comments into Go.

## Depend on an interface of the query methods

An interface of the query methods lets your code accept either the real queries or a stand-in in tests. Turn it on beneath the selected database's `go` section in `sgl.yaml`:

```yaml
version: 1
databases:
  - name: app
    dialect: sqlite
    go:
      package: store
      out: internal/store
      interface:
        enabled: true
        name: Querier
```

The later YAML snippets on this page show only that database's `go` section. Merge them there, because `go` is not a top-level configuration key.

`sgl generate` then writes `querier_interface.go`, which lists the method of every query
with the signature the emitter generated, and asserts that `*Queries` implements it. Write
code that takes the interface, so it runs against the database, inside a transaction
(`WithTx` returns a `*Queries`) or against a stand-in:

```go
func ArchiveAuthor(ctx context.Context, queries store.Querier, id int64) error {
	author, err := queries.GetAuthor(ctx, id)
	if err != nil {
		return err
	}
	return queries.DeleteAuthor(ctx, author.ID)
}
```

In a test, write a stand-in that embeds the interface and implements only the methods the
code calls, so any other method panics if called:

```go
type fakeAuthors struct {
	store.Querier
	deleted []int64
}

func (fake *fakeAuthors) GetAuthor(ctx context.Context, id int64) (store.GetAuthorRow, error) {
	return store.GetAuthorRow{ID: id, Name: "Ada"}, nil
}

func (fake *fakeAuthors) DeleteAuthor(ctx context.Context, id int64) error {
	fake.deleted = append(fake.deleted, id)
	return nil
}
```

If you prefer generated mocks, tools that read an interface, such as `mockgen` in source mode, read `querier_interface.go` as they would a hand-written one.

## Add struct tags to fields

Field tags let other libraries, such as validators or database mappers, read the generated structs. To give every field that holds a column the same tags, set `go.struct_tags`, where `{name}` stands for the column's name:

```yaml
go:
  struct_tags:
    db: "{name}"
```

Give one column's fields tags of their own with a column override, or with a `sgl.column`
directive in a migration or a query header. A `json` tag among them replaces the generated one:

```yaml
go:
  types:
    overrides:
      - column: users.email
        struct_tags:
          validate: "required,email"
```

The directive form sits beside the column's table in a migration. This one hides the password hash from JSON:

```sql
CREATE TABLE users (id BIGINT PRIMARY KEY, email TEXT NOT NULL, password_hash TEXT NOT NULL);
-- sgl.column(users.password_hash, struct_tags: 'json:"-"')
```

With `db: "{name}"` from `go.struct_tags` as well, the generated model carries all three sets of tags:

```go
type Users struct {
	ID           int64  `json:"id" db:"id"`
	Email        string `json:"email" db:"email" validate:"required,email"`
	PasswordHash string `json:"-" db:"password_hash"`
}
```

When several sources tag the same key, the query header's directive wins over the migration's, the migration's over the override's and the override's over `go.struct_tags`. A row field reading the column gets its tags too, whether it reads it directly, through a view or through a cast, but `Params` structs carry no tags.

## Choose the JSON tag style

By default each generated `json` tag repeats the column name as written. Set the case and the empty-value option under `go.json_tags`:

```yaml
go:
  json_tags:
    case: camel       # snake, camel or pascal
    omitempty: true
```

`author_id` becomes `json:"authorId,omitzero"` because its nullable field is a `Null` value. A non-null field such as `title` becomes `json:"title,omitempty"`. Two columns whose names collide once cased stay apart (`userName`, `userName2`). To leave the `json` tags out entirely, set `omit: true`, although a column's own struct tags can still give one.

## Return an empty slice for no rows

By default a `many` method returns `nil` when no row matches, which JSON encodes as `null`. To return an empty slice instead, turn on `go.empty_slices`:

```yaml
go:
  empty_slices: true
```

A `many` method and a runtime builder's `All` then return `[]Row{}`, so a handler that encodes the result writes `[]`.

## Return a table's model or a shared row type

If a query selects a table's whole row, name the table with `model:` so the query returns
the table's model, the struct `models.go` declares, instead of a Row struct of its own:

```sql
-- sgl.query(ListAuthors, many, model: authors)
SELECT * FROM authors ORDER BY name;
```

`ListAuthors` then returns `[]Authors`, which a caller can pass wherever it takes an author.
To share a struct between queries that select the same columns, give each the same `row:`
name. The first of them, by file and then by name, declares it:

```sql
-- sgl.query(ListAuthorNames, many, row: AuthorName)
SELECT id, name FROM authors ORDER BY name;

-- sgl.query(SearchAuthorNames, many, row: AuthorName)
SELECT name, id FROM authors WHERE name LIKE $1;
```

The columns must supply the struct's fields by name, with the same Go types and struct tags,
in any order. A query whose columns do not match reports error [Q065](../reference/diagnostics.md#q065),
which lists what differs. To return the model from every query whose rows are a table's model,
without the keyword, turn on `go.reuse_models`:

```yaml
go:
  reuse_models: true
```

A query reading other columns, such as one joining a second table, keeps its Row struct, as [rows read into a model or a shared row type](../reference/directives.md#rows-read-into-a-model-or-a-shared-row-type) explains.

## Order struct fields by size

The fields of a generated struct follow the order of the SQL, which can leave unused space between them. To order them by size, turn on `go.align_fields`:

```yaml
go:
  align_fields: true
```

A struct then usually takes less memory, and the garbage collector has less of it to scan. It helps most for queries that return many rows. Two things change for your own code. `encoding/json` writes the fields in the new order, and a struct built without field names must name them. See [field order](../reference/generated-go.md#field-order-alignfields).

## Write doc comments from the SQL

Comments you write in SQL can become Go doc comments, so the generated API documents itself. Turn on `go.doc_comments`:

```yaml
go:
  doc_comments: true
```

Then write prose comment lines in a query's header, and they become the doc comment of its method and of the interface's method:

```sql
-- GetAuthor reads one author.
--
-- It fails with sql.ErrNoRows when none matches.
-- sgl.query(GetAuthor, one)
SELECT id, name FROM authors WHERE id = $1;
```

Schema comments carry over too. A table's or a column's comment becomes the doc comment of its model or field, taken from
`COMMENT ON TABLE` and `COMMENT ON COLUMN` on PostgreSQL, CockroachDB, TimescaleDB and
DuckDB and from `COMMENT` clauses on MySQL, MariaDB and ClickHouse. [Generated Go](../reference/generated-go.md) lists the files these settings change, and [configuration](../reference/configuration.md#generated-code-go) describes every key.
