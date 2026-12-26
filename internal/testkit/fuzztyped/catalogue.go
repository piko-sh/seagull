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

package fuzztyped

import (
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

const (
	// anonymousPlaceholder is the placeholder of the dialects that count them.
	anonymousPlaceholder = "?"

	// tablePrefix starts every value family's table name.
	tablePrefix = "typed_"

	// enumDeclaration creates the enumerated type where it is a separate type.
	enumDeclaration = "CREATE TYPE typed_mood AS ENUM ('sad', 'ok', 'happy');"
)

// Supported reports whether the package models an engine.
//
// Takes engine (string) which names the dialect.
//
// Returns bool which is true for the eight modelled dialects.
func Supported(engine string) bool {
	switch engine {
	case engineprofile.Postgres, engineprofile.TimescaleDB, engineprofile.CockroachDB, engineprofile.MySQL, engineprofile.MariaDB, engineprofile.SQLite, engineprofile.DuckDB, engineprofile.ClickHouse:
		return true
	default:
		return false
	}
}

// admitted lists the families an engine stores, in stable order.
//
// Takes engine (string) which names the dialect.
//
// Returns []*family which excludes the families the engine lacks.
func admitted(engine string) []*family {
	var result []*family
	for index := range families {
		if _, excluded := families[index].excluded[engine]; !excluded {
			result = append(result, &families[index])
		}
	}
	return result
}

// Schema creates every admitted family's table and the expression table.
//
// Takes engine (string) which names the dialect.
//
// Returns []string which holds the statements in order.
func Schema(engine string) []string {
	var statements []string
	identifier, suffix := "BIGINT NOT NULL", ""
	switch engine {
	case engineprofile.SQLite:
		identifier = "INTEGER NOT NULL"
	case engineprofile.ClickHouse:
		identifier, suffix = "Int64", " ENGINE = Memory"
	}
	for _, entry := range admitted(engine) {
		native := entry.native(engine)
		if entry.name == "Enum" && native == "typed_mood" {
			statements = append(statements, enumDeclaration)
		}
		if entry.required && engine != engineprofile.ClickHouse {
			native += " NOT NULL"
		}
		statements = append(statements, fmt.Sprintf("CREATE TABLE %s%s (id %s, v %s)%s;", tablePrefix, strings.ToLower(entry.name), identifier, native, suffix))
	}
	return append(statements, expressionSchema(engine, identifier, suffix))
}

// Queries writes every admitted family's methods and the expression queries.
//
// Takes engine (string) which names the dialect.
//
// Returns string which holds the query file.
func Queries(engine string) string {
	var file strings.Builder
	for _, entry := range admitted(engine) {
		table := tablePrefix + strings.ToLower(entry.name)
		identifier, value := placeholders(engine, entry)
		fmt.Fprintf(&file, "-- sgl.query(Insert%s, exec)\nINSERT INTO %s (id, v) VALUES (%s, %s);\n\n", entry.name, table, identifier, value)
		fmt.Fprintf(&file, "-- sgl.query(Read%s, many)\nSELECT id, v FROM %s ORDER BY id;\n\n", entry.name, table)
		if entry.filtered {
			only, declared := filterParameter(engine, entry)
			fmt.Fprintf(&file, "-- sgl.query(Where%s, many)\n%sSELECT id FROM %s WHERE v = %s ORDER BY id;\n\n", entry.name, declared, table, only)
			fmt.Fprintf(&file, "-- sgl.query(Join%s, many)\n%sSELECT a.id FROM %s a JOIN %s b ON b.id = a.id AND b.v = %s ORDER BY a.id;\n\n",
				entry.name, declared, table, table, only)
		}
		if engine != engineprofile.ClickHouse {
			fmt.Fprintf(&file, "-- sgl.query(Update%s, exec)\nUPDATE %s SET v = %s WHERE id = %s;\n\n", entry.name, table, value, identifier)
		}
	}
	if query := float32WordQuery(engine); query != "" {
		file.WriteString("-- sgl.query(ReadFloat32Word, many)\n" + query + ";\n\n")
	}
	file.WriteString(expressionQueries(engine))
	return file.String()
}

// QueryCount returns the number of queries Queries writes.
//
// Takes engine (string) which names the dialect.
//
// Returns int which is the number of generated methods required.
func QueryCount(engine string) int {
	count := len(admittedExpressions(engine))
	if float32WordQuery(engine) != "" {
		count++
	}
	for _, entry := range admitted(engine) {
		count += 2
		if entry.filtered {
			count += 2
		}
		if engine != engineprofile.ClickHouse {
			count++
		}
	}
	return count
}

// float32WordQuery returns a parameter with an independent bit-level result.
//
// Takes engine (string) which is the engine profile name.
//
// Returns string which is the query, or empty for engines other than ClickHouse and
// DuckDB.
func float32WordQuery(engine string) string {
	switch engine {
	case engineprofile.ClickHouse:
		return "SELECT CAST(reinterpretAsUInt32({value:Float32}) AS UInt32) AS word"
	case engineprofile.DuckDB:
		return "SELECT CAST($1 AS FLOAT) AS word"
	default:
		return ""
	}
}

// parameter writes the engine's placeholder for the numbered parameter.
//
// Takes engine (string) which names the dialect.
// Takes number (int) which is the parameter's position, from one.
// Takes native (string) which is the parameter's ClickHouse type.
//
// Returns string which is the placeholder.
func parameter(engine string, number int, native string) string {
	switch engine {
	case engineprofile.MySQL, engineprofile.MariaDB:
		return anonymousPlaceholder
	case engineprofile.SQLite:
		return fmt.Sprintf("?%d", number)
	case engineprofile.ClickHouse:
		return fmt.Sprintf("{p%d:%s}", number, native)
	default:
		return fmt.Sprintf("$%d", number)
	}
}

// filterParameter writes the parameter of a family's filters, declared nullable where the
// column is, as a filter that passes NULL needs.
//
// Takes engine (string) which names the dialect.
// Takes entry (*family) which selects the value's type.
//
// Returns placeholder (string) which is the parameter in the query.
// Returns declaration (string) which is its directive line, or empty where it needs none.
func filterParameter(engine string, entry *family) (placeholder, declaration string) {
	placeholder = parameter(engine, 1, entry.native(engine))
	if entry.required || engine == engineprofile.ClickHouse {
		return placeholder, ""
	}
	if placeholder == anonymousPlaceholder {
		placeholder = "?1"
	}
	return placeholder, "-- " + placeholder + " as sgl.param(v, nullable: true)\n"
}

// placeholders writes the identifier and value parameters of a family's queries.
//
// Takes engine (string) which names the dialect.
// Takes entry (*family) which selects the value's type.
//
// Returns identifier (string) which is the identifier parameter.
// Returns value (string) which is the value parameter.
func placeholders(engine string, entry *family) (identifier, value string) {
	switch engine {
	case engineprofile.MySQL, engineprofile.MariaDB:
		return anonymousPlaceholder, anonymousPlaceholder
	case engineprofile.SQLite:
		return "?1", "?2"
	case engineprofile.ClickHouse:
		return "{id:Int64}", "{v:" + entry.native(engine) + "}"
	default:
		return "$1", "$2"
	}
}
