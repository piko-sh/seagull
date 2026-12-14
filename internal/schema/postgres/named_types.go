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

package postgres

import (
	"context"
	"database/sql"
	"errors"

	"seagull.sh/seagull/internal/schema/internal/rowscan"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// declaredTypeColumns identifies each declared type and its implicit array.
	declaredTypeColumns = `SELECT n.nspname, t.typname, t.typtype::text, COALESCE(a.typname, ''), `

	// declaredTypeTables joins each type to its schema and optional array type.
	declaredTypeTables = ` FROM pg_catalog.pg_type t
         JOIN pg_catalog.pg_namespace n ON n.oid = t.typnamespace
         LEFT JOIN pg_catalog.pg_type a ON a.oid = t.typarray `

	// declaredTypeScope selects user enums, ranges and multiranges in scope.
	declaredTypeScope = ` WHERE t.typtype IN ('e', 'r', 'm') AND ` + inCoveredSchema + ` AND ` + notExtensionType

	// typeMetadataQuery reads each covered declared type once, including enums without
	// labels.
	typeMetadataQuery = declaredTypeColumns + `COALESCE(pg_catalog.obj_description(t.oid, 'pg_type'), ''),
         COALESCE(pg_catalog.obj_description(a.oid, 'pg_type'), '')` + declaredTypeTables + declaredTypeScope

	// showTypeMetadataQuery reads CockroachDB comments by qualified name. The server stores
	// them under descriptor IDs and refuses comments on implicit arrays.
	showTypeMetadataQuery = declaredTypeColumns + `COALESCE(shown.comment, ''), ''` + declaredTypeTables +
		` LEFT JOIN [SHOW TYPES WITH COMMENT] AS shown ON shown."schema" = n.nspname AND shown.name = t.typname` + declaredTypeScope

	// rangePairsQuery includes both ends when either end is visible. A multirange can belong
	// to a different schema from its range.
	rangePairsQuery = `WITH covered_names AS (` + coveredSchemas + `)
         SELECT rn.nspname, rt.typname, mn.nspname, mt.typname,
            base.typname, bn.nspname, base.typtype::text,
            (CASE WHEN element.oid IS NULL THEN 0 ELSE 1 END)::integer,
            pg_catalog.format_type(pair.rngsubtype, NULL)
         FROM pg_catalog.pg_range pair
         JOIN pg_catalog.pg_type rt ON rt.oid = pair.rngtypid
         JOIN pg_catalog.pg_namespace rn ON rn.oid = rt.typnamespace
         JOIN pg_catalog.pg_type mt ON mt.oid = pair.rngmultitypid
         JOIN pg_catalog.pg_namespace mn ON mn.oid = mt.typnamespace
         JOIN pg_catalog.pg_type subtype ON subtype.oid = pair.rngsubtype
         LEFT JOIN pg_catalog.pg_type element ON element.oid = subtype.typelem AND subtype.typlen = -1
         JOIN pg_catalog.pg_type base ON base.oid = COALESCE(element.oid, subtype.oid)
         JOIN pg_catalog.pg_namespace bn ON bn.oid = base.typnamespace
         WHERE rn.nspname IN (SELECT nspname FROM covered_names)
            OR mn.nspname IN (SELECT nspname FROM covered_names)`
)

// introspectRanges follows the links after enum labels are known. A server without any
// visible declared ranges has no pairs to query.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds visible ranges by schema.
// Takes resolver (*typeResolver) which resolves each range subtype.
//
// Returns error when the range pairs cannot be read.
func (provider *Source) introspectRanges(ctx context.Context, catalogue *sqlmodel.Catalogue, resolver *typeResolver) error {
	for _, schema := range catalogue.Schemas {
		if len(schema.RangeTypes) > 0 {
			return provider.readRangePairs(ctx, catalogue, resolver)
		}
	}
	return nil
}

// readTypeMetadata records the names, comments and array names of enums, ranges and
// multiranges in the selected schemas.
//
// Takes catalogue (*sqlmodel.Catalogue) which receives the type metadata.
// Takes showTypeComments (bool) which enables the WITH COMMENT query when supported.
//
// Returns error when querying, reading or closing the result fails.
func (provider *Source) readTypeMetadata(ctx context.Context, catalogue *sqlmodel.Catalogue, showTypeComments bool) (err error) {
	rows, queryError := provider.declaredTypeRows(ctx, showTypeComments)
	if queryError != nil {
		return queryError
	}
	defer rowscan.Close(rows, &err)

	for rows.Next() {
		var schemaName, name, kind, comment string
		var array sqlmodel.TypeArray
		if scanError := rows.Scan(&schemaName, &name, &kind, &array.Name, &comment, &array.Comment); scanError != nil {
			return scanError
		}
		schema := catalogue.Schemas[schemaName]
		if schema == nil {
			continue
		}
		if kind == typeKindEnum {
			enum := &sqlmodel.Enum{Schema: schemaName, Name: name, Values: nil, Array: nil, Comment: comment, Origin: sqlmodel.MigrationOrigin{}, IsExternal: false}
			schema.Enums[name] = enum
			if array.Name != "" && (array.Name != "_"+name || array.Comment != "") {
				enum.Array = &array
			}
			continue
		}
		if schema.RangeTypes == nil {
			schema.RangeTypes = make(map[string]*sqlmodel.RangeType)
		}
		schema.RangeTypes[name] = &sqlmodel.RangeType{Schema: schemaName, Name: name, Multirange: kind == typeKindMultirange,
			Array: array, Comment: comment, Peer: sqlmodel.TableName{}, Subtype: nil, Origin: sqlmodel.MigrationOrigin{}}
	}
	return rows.Err()
}

// declaredTypeRows uses the PostgreSQL catalogue on releases that lack the WITH COMMENT
// syntax. All other query errors remain visible to the caller.
//
// Takes showTypeComments (bool) which requests comments through WITH COMMENT first.
//
// Returns *sql.Rows which the caller closes after reading type metadata.
// Returns error when the metadata query fails.
func (provider *Source) declaredTypeRows(ctx context.Context, showTypeComments bool) (*sql.Rows, error) {
	if showTypeComments {
		rows, err := provider.database.QueryContext(ctx, showTypeMetadataQuery)
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != "42601" {
			return rows, err
		}
	}
	return provider.database.QueryContext(ctx, typeMetadataQuery)
}

// readRangePairs attaches the qualified peer identity to each covered member. Only the
// range declares the subtype, which may itself be a domain, an enum or an array.
//
// Takes catalogue (*sqlmodel.Catalogue) which receives the linked range types.
// Takes resolver (*typeResolver) which resolves each range subtype.
//
// Returns err (error) when querying, scanning or closing the rows fails.
func (provider *Source) readRangePairs(ctx context.Context, catalogue *sqlmodel.Catalogue, resolver *typeResolver) (err error) {
	rows, queryError := provider.database.QueryContext(ctx, rangePairsQuery)
	if queryError != nil {
		return queryError
	}
	defer rowscan.Close(rows, &err)
	for rows.Next() {
		var first, second sqlmodel.TableName
		var subtype typeDescription
		fields := append([]any{&first.Schema, &first.Name, &second.Schema, &second.Name}, subtype.scanDestinations()...)
		if scanError := rows.Scan(fields...); scanError != nil {
			return scanError
		}
		if schema := catalogue.Schemas[first.Schema]; schema != nil {
			if member := schema.RangeTypes[first.Name]; member != nil {
				member.Peer = second
				column := resolver.column(first.Schema+"."+first.Name, "subtype", subtype, true)
				attachTypeEnumValues(catalogue, &column.SQLType)
				value := column.ValueType()
				member.Subtype = &value
			}
		}
		if schema := catalogue.Schemas[second.Schema]; schema != nil {
			if member := schema.RangeTypes[second.Name]; member != nil {
				member.Peer = first
			}
		}
	}
	return rows.Err()
}
