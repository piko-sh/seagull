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

package gogen

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// ReadAsIs scans a column into its field as the driver returns it.
	ReadAsIs ReadKind = iota

	// ReadRaw scans a column into a raw local of a Go type of the driver's own and converts
	// it after the scan.
	ReadRaw

	// ReadConverting scans a column through the driver's converting scan adapter.
	ReadConverting

	// ReadJSON scans a column the SQL wraps in the dialect's to-JSON function through the
	// JSON scan adapter.
	ReadJSON

	// ReadArrayText scans an array the driver returns in its text form through the array
	// scanner.
	ReadArrayText

	// ReadEnumNull scans a nullable enum into its Null field, which reads the strings
	// itself.
	ReadEnumNull

	// ReadEnumAddress scans a NOT NULL enum value through a conversion of its field's
	// address to a string pointer.
	ReadEnumAddress

	// ReadEnumStrings scans an enum into a field of the raw local through Go's own strings
	// and converts it after the scan.
	ReadEnumStrings

	// ReadOverride scans a column whose Go type an override chose through the driver's
	// override scan adapter.
	ReadOverride

	// ReadNarrowNumber scans a narrow number through the generated number scanner.
	ReadNarrowNumber

	// ReadParentText reuses the last owned string in a grouped parent column.
	ReadParentText
)

// ReadKind says how the generated code reads one output column.
type ReadKind uint8

// ColumnRead is how the generated code reads one output column. It is a conversion from
// the column's engine type and nullability to its Go destination, planned once per query
// from the analysis, the rendering and the driver's capabilities.
type ColumnRead struct {
	// Holding says how the column's Go type holds the enum type it converts to, for the enum
	// kinds.
	Holding EnumHolding

	// Kind is how the column is read.
	Kind ReadKind

	// Retains reports that the selected destination or scan adapter may keep storage from a
	// previous row. Such a read needs a fresh destination for every row.
	Retains bool

	// Unwrapped reports a column the driver can read only through the dialect's to-JSON
	// function that the query's SQL could not wrap.
	Unwrapped bool
}

// ColumnRewrite is what the read plan decides, before a query is rendered, about
// rewriting one result column in the select list.
type ColumnRewrite struct {
	// Conflict says how the query's clauses use the column when Conflicts.
	Conflict RewriteConflict

	// Wrap is the wrap the renderer writes around the column when Wraps.
	Wrap emitkit.ColumnWrap

	// Wraps reports that the renderer wraps the column.
	Wraps bool

	// Conflicts reports a column the driver reads through a rewrite that the query's own
	// clauses use, so it is left as it is written.
	Conflicts bool

	// Refused reports a conflicting column the driver has no other way to read, which
	// refuses the query.
	Refused bool
}

// readRule is one row of the read table, naming the kind it gives and the columns it
// applies to.
type readRule struct {
	// applies reports whether the rule reads a column.
	applies func(emission *PackagePlan, column readColumn) bool

	// kind is how the rule reads the column.
	kind ReadKind
}

// readColumn is what the read table looks at for one output column.
type readColumn struct {
	// column is the output column.
	column *sqlmodel.OutputColumn

	// resolver maps the request's SQL types.
	resolver gomodel.GoTypeResolver

	// groupTable is the table whose values the grouped result shares across detail rows.
	groupTable string

	// holding says how its Go type holds an enum the driver scans only as strings.
	holding EnumHolding

	// wrapped reports that the rendered SQL wraps the column.
	wrapped bool

	// wrap is how the rendered SQL wraps it.
	wrap emitkit.ColumnWrapKind
}

// readRules is the read table. The first rule that applies to a column wins, so the order
// of the rules is their precedence, and a column no rule reads is read as it is.
var readRules = []readRule{
	{kind: ReadRaw, applies: func(e *PackagePlan, c readColumn) bool { return e.readsRaw(c.column) }},
	{kind: ReadConverting, applies: func(e *PackagePlan, c readColumn) bool { return e.convertsColumn(c.column, c.wrapped) }},
	{kind: ReadJSON, applies: func(_ *PackagePlan, c readColumn) bool { return c.wrapped && c.wrap == emitkit.ColumnWrapJSON }},
	{kind: ReadArrayText, applies: func(e *PackagePlan, c readColumn) bool { return e.readsArrayText(c.column) }},
	{kind: ReadEnumNull, applies: func(_ *PackagePlan, c readColumn) bool { return c.holding.Null }},
	{kind: ReadEnumAddress, applies: func(_ *PackagePlan, c readColumn) bool {
		return c.holding.Shape == EnumValue && !c.holding.Pointer
	}},
	{kind: ReadEnumStrings, applies: func(_ *PackagePlan, c readColumn) bool { return c.holding.Shape != 0 }},
	{kind: ReadOverride, applies: func(e *PackagePlan, c readColumn) bool { return e.readsOverride(c.column) }},
	{kind: ReadNarrowNumber, applies: func(e *PackagePlan, c readColumn) bool {
		column := c.column
		return e.Driver.Connection.ScansNarrowNumbers &&
			narrowNumber(ChosenGoType(c.resolver, gomodel.OutputOverride(c.resolver, column), column.SQLType, column.Nullable))
	}},
	{kind: ReadParentText, applies: func(e *PackagePlan, c readColumn) bool {
		column := c.column
		return e.Driver.Capabilities.ReadsTextProtocolBytes && c.groupTable != "" &&
			column.IsEmbedded && strings.EqualFold(column.EmbedTable, c.groupTable) &&
			column.SQLType.Category == sqlmodel.TypeCategoryText && !column.Nullable &&
			gomodel.OutputOverride(c.resolver, column) == nil &&
			BuiltinKind(ChosenGoType(c.resolver, nil, column.SQLType, false)) == reflect.String
	}},
}

// GroupKey splits a query's first grouping key into its optional table and column.
//
// Takes query (*sqlmodel.AnalysedQuery) which supplies the query being generated.
//
// Returns string which names the grouping table, empty for an unqualified key.
// Returns string which names the key column, empty when the query has no group key.
func GroupKey(query *sqlmodel.AnalysedQuery) (table, column string) {
	if len(query.GroupByKey) == 0 {
		return "", ""
	}
	table, column, qualified := strings.Cut(query.GroupByKey[0], ".")
	if !qualified {
		return "", query.GroupByKey[0]
	}
	return table, column
}

// Rewrite selects a projection rewrite that preserves the query's ordering and grouping.
//
// Rewriting a column can change DISTINCT comparisons, ORDER BY results or the type of one
// branch of a compound statement. The planner keeps the original projection in those
// cases. A decimal cast to text at fixed scale preserves DISTINCT.
//
// Takes query (*sqlmodel.AnalysedQuery) which holds the columns and the shape of the
// statement.
// Takes index (int) which is the result column.
//
// Returns ColumnRewrite which is the decision.
func (e *PackagePlan) Rewrite(query *sqlmodel.AnalysedQuery, index int) ColumnRewrite {
	return e.rewrite(query, index, e.usesGroupedProjection(query))
}

// rewrite decides how to read one result in the selected projection.
//
// Takes query (*sqlmodel.AnalysedQuery) which supplies the query being generated.
// Takes index (int) which selects the column by position.
// Takes grouped (bool) which reports whether the query groups result rows.
//
// Returns ColumnRewrite which describes the selected projection rewrite.
func (e *PackagePlan) rewrite(query *sqlmodel.AnalysedQuery, index int, grouped bool) ColumnRewrite {
	column := &query.OutputColumns[index]
	wrap, wraps := e.columnWrap(column)
	if !wraps {
		return ColumnRewrite{}
	}
	conflict, conflicts := rewriteConflict(query, index, wrap)
	if !conflicts || grouped {
		return ColumnRewrite{Wrap: wrap, Conflict: RewriteConflict{}, Wraps: true, Conflicts: false, Refused: false}
	}
	return ColumnRewrite{Wrap: emitkit.ColumnWrap{}, Conflict: conflict, Wraps: false, Conflicts: true, Refused: !e.convertsColumn(column, false)}
}

// usesGroupedProjection selects a native grouped result when a driver's only read of one
// of its grouping aliases would otherwise change the groups.
//
// Takes query (*sqlmodel.AnalysedQuery) which supplies the query being generated.
//
// Returns bool which reports whether projection must preserve grouping.
func (e *PackagePlan) usesGroupedProjection(query *sqlmodel.AnalysedQuery) bool {
	if query.GroupedProjection == nil {
		return false
	}
	for _, index := range query.ResultShape.Grouped {
		if index < 0 || index >= len(query.OutputColumns) {
			continue
		}
		column := &query.OutputColumns[index]
		if _, wraps := e.columnWrap(column); wraps && !e.convertsColumn(column, false) {
			return true
		}
	}
	return false
}

// RewriteRefusals refuses a query whose own clauses use a result column the driver reads
// only through a rewrite of the select list, as Rewrite decides.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns []emit.Problem which holds one problem for the first such column, or nothing.
func (e *PackagePlan) RewriteRefusals(query *sqlmodel.AnalysedQuery) []emit.Problem {
	grouped := e.usesGroupedProjection(query)
	for index := range query.OutputColumns {
		rewrite := e.rewrite(query, index, grouped)
		if !rewrite.Refused {
			continue
		}
		return []emit.Problem{{
			Query: query,
			Code:  diag.CodeEmitterUnsupported,
			Message: fmt.Sprintf("column %q is read through a rewrite of the select list, which the query uses in %s; %s",
				query.OutputColumns[index].Name, rewrite.Conflict.Reason, rewrite.Conflict.Suggestion),
			Severity: diag.SeverityError,
		}}
	}
	return nil
}

// ColumnReads returns how the generated code reads each output column of one of the
// request's queries.
//
// Takes analysed (*sqlmodel.AnalysedQuery) which is one of the request's queries.
//
// Returns []ColumnRead which holds one read per output column.
// Returns error when the query cannot be rendered.
func (e *PackagePlan) ColumnReads(analysed *sqlmodel.AnalysedQuery) ([]ColumnRead, error) {
	query, ok := e.queries[analysed]
	if !ok {
		return nil, fmt.Errorf(queryErrorFormat, analysed.Name, errUnnamedQuery)
	}
	return query.Reads, nil
}

// planReads plans how each output column of a rendered query is read.
//
// Takes analysed (*sqlmodel.AnalysedQuery) which is the query.
// Takes marks (*emitkit.Marks) which say which columns the rendered SQL wraps.
//
// Returns []ColumnRead which holds one read per output column.
func (e *PackagePlan) planReads(analysed *sqlmodel.AnalysedQuery, marks *emitkit.Marks) []ColumnRead {
	columns := analysed.OutputColumns
	reads := make([]ColumnRead, len(columns))
	groupTable, _ := GroupKey(analysed)
	for index := range columns {
		column := &columns[index]
		kind, wrapped := marks.Wrapped[index]
		candidate := readColumn{
			groupTable: groupTable,
			column:     column,
			holding:    e.Driver.Enums.Scanned(column, e.Request.Types),
			resolver:   e.Request.Types,
			wrapped:    wrapped,
			wrap:       kind,
		}
		reads[index] = ColumnRead{
			Holding:   candidate.holding,
			Kind:      e.readKind(candidate),
			Retains:   e.retainsScan(candidate),
			Unwrapped: !wrapped && e.needsJSONWrap(column),
		}
	}
	return reads
}

// retainsScan reports whether scanning another row requires a fresh destination.
//
// Custom mappings and scan adapters can retain references to the destination.
//
// Takes c (readColumn) which describes the column and its read strategy.
//
// Returns bool which reports whether each row needs separate scan storage.
func (e *PackagePlan) retainsScan(c readColumn) bool {
	if c.resolver == nil || e.readsOverride(c.column) {
		return true
	}
	if override := gomodel.OutputOverride(c.resolver, c.column); override != nil {
		return c.wrapped || e.convertsColumn(c.column, c.wrapped) ||
			!copiedByScan(ChosenGoType(c.resolver, override, c.column.SQLType, c.column.Nullable))
	}
	if c.wrapped && c.wrap == emitkit.ColumnWrapJSON && e.Request.Style.JSONScanInto != (gomodel.GoType{}) {
		return true
	}
	if known, ok := c.resolver.(interface {
		ReusableScanDestination(sqlmodel.SQLType, bool) bool
	}); ok {
		if known.ReusableScanDestination(c.column.SQLType, c.column.Nullable) {
			return false
		}
	}
	return c.wrapped || e.convertsColumn(c.column, c.wrapped) ||
		!simpleScanValue(ChosenGoType(c.resolver, nil, c.column.SQLType, c.column.Nullable))
}

// copiedByScan reports whether a type an override chose keeps nothing of the row it was
// scanned from. Bytes are among them, because every driver copies them into new storage.
//
// Takes value (gomodel.GoType) which describes the scan destination.
//
// Returns bool which is false for a type whose own Scan method may keep its destination.
func copiedByScan(value gomodel.GoType) bool {
	if held, isNull := StandardNull(value); isNull {
		value = held
	}
	return HoldsBytes(value) || simpleScanValue(value)
}

// simpleScanValue recognises Go value destinations even for a host-supplied mapper.
//
// Takes value (gomodel.GoType) which describes the scan destination.
//
// Returns bool which reports whether a scanned value can be copied independently.
func simpleScanValue(value gomodel.GoType) bool {
	if gomodel.IsNullValue(value) {
		return simpleScanValue(value.Composite.Arguments[0])
	}
	if value.Composite != nil {
		return false
	}
	value.Name = strings.TrimPrefix(value.Name, "*")
	switch value.Package {
	case "":
		kind := primitiveKinds[value.Name]
		return kind >= reflect.Bool && kind <= reflect.Float64 || kind == reflect.String ||
			value.Name == "true" || value.Name == "false" || value.Name == "iota"
	case "time":
		return value.Name == "Time" || value.Name == "Duration"
	case "database/sql":
		switch value.Name {
		case "NullBool", "NullByte", "NullFloat64", "NullInt16", "NullInt32", "NullInt64", "NullString", "NullTime":
			return true
		}
	}
	return false
}

// readKind returns the kind of the first read rule that applies to a column.
//
// Takes column (readColumn) which is the column.
//
// Returns ReadKind which is the kind, or ReadAsIs when no rule applies.
func (e *PackagePlan) readKind(column readColumn) ReadKind {
	for index := range readRules {
		if readRules[index].applies(e, column) {
			return readRules[index].kind
		}
	}
	return ReadAsIs
}

// rewriteConflict reports whether a query's own clauses use one of its result columns in
// a way a rewrite in the select list would change.
//
// Takes query (*sqlmodel.AnalysedQuery) which holds the columns and the shape of the
// statement.
// Takes index (int) which is the result column.
// Takes wrap (emitkit.ColumnWrap) which is the rewrite.
//
// Returns RewriteConflict which describes the conflict.
// Returns bool which is true when the query uses the column so.
func rewriteConflict(query *sqlmodel.AnalysedQuery, index int, wrap emitkit.ColumnWrap) (RewriteConflict, bool) {
	column := &query.OutputColumns[index]
	shape := &query.ResultShape
	decimalText := wrap.Kind == emitkit.ColumnWrapText && column.SQLType.Category == sqlmodel.TypeCategoryDecimal
	switch {
	case shape.Compound:
		return RewriteConflict{
			Reason:     "a UNION, INTERSECT or EXCEPT, whose other branches the rewrite does not reach",
			Suggestion: "select the compound statement's rows from a derived table, such as SELECT ... FROM (... UNION ...) AS rows",
		}, true
	case shape.Distinct && !decimalText:
		return RewriteConflict{
			Reason:     "DISTINCT, which would compare the rewritten value rather than the column's own",
			Suggestion: "apply DISTINCT in a derived table and select its columns, such as SELECT ... FROM (SELECT DISTINCT ...) AS rows",
		}, true
	case shape.Ordinal:
		return RewriteConflict{
			Reason:     "an ORDER BY or GROUP BY position, which would use the rewritten value rather than the column's own",
			Suggestion: "name the column by its table instead of its position, such as ORDER BY " + qualifiedSource(column),
		}, true
	case slices.Contains(shape.Grouped, index):
		return RewriteConflict{
			Reason:     "a GROUP BY of its output alias, which would group the rewritten value",
			Suggestion: "group the native column in a derived table and select its result",
		}, true
	case slices.Contains(shape.Named, index):
		return RewriteConflict{
			Reason:     "an ORDER BY of its output name, which would sort the rewritten value rather than the column's own",
			Suggestion: "qualify the column with its table, such as ORDER BY " + qualifiedSource(column),
		}, true
	default:
		return RewriteConflict{}, false
	}
}

// narrowNumber reports whether a Go type is one of the number types database/sql fills
// from a driver's int64 or float64 through text. These are int, a narrower integer and
// float32.
//
// Takes goType (gomodel.GoType) which is the Go type.
//
// Returns bool which is true for such a type.
func narrowNumber(goType gomodel.GoType) bool {
	if goType.Composite != nil || goType.Package != "" {
		return false
	}
	switch primitiveKinds[goType.Name] {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Float32:
		return true
	default:
		return false
	}
}
