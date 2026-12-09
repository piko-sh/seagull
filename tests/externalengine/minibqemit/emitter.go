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

package minibqemit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/format"
	"slices"
	"strings"
	"text/template"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_kit"
)

const (
	// fileName is the name of the one file the emitter generates.
	fileName = "queries.go"

	// receiver is the receiver of the generated Queries methods.
	receiver = "queries"
)

var (
	_ emit.EmitterPort = (*Emitter)(nil)

	_ emit.ReserverPort = (*Emitter)(nil)

	// ErrUnsupported reports a query the emitter has no code for.
	ErrUnsupported = errors.New("minibqemit cannot generate this query")

	// ErrNoNamingPlan reports a missing or incomplete naming plan.
	ErrNoNamingPlan = errors.New("minibqemit needs the naming plan the generator makes")

	// goTypes pairs each SQL type category the emitter reads with its Go type.
	goTypes = []categoryType{
		{category: dialect.TypeCategoryInteger, goType: "int64"},
		{category: dialect.TypeCategoryFloat, goType: "float64"},
		{category: dialect.TypeCategoryDecimal, goType: "string"},
		{category: dialect.TypeCategoryText, goType: "string"},
		{category: dialect.TypeCategoryBoolean, goType: "bool"},
		{category: dialect.TypeCategoryBinary, goType: "[]byte"},
		{category: dialect.TypeCategoryTemporal, goType: "time.Time"},
	}

	// locals lists the names the generated method bodies declare, which the naming plan
	// keeps every argument clear of.
	locals = []string{"ctx", "err", "item", "result", "row", "rows"}

	// imports lists the packages the generated file may import.
	imports = []string{"context", "fmt", "time"}

	// declarations lists the package-level names the generated file declares besides those
	// the naming plan chooses.
	declarations = []string{"New", "Queries", "Runner", "assign", "assignNullable"}

	// fileTemplate writes the generated file.
	fileTemplate = template.Must(template.New(fileName).Parse(fileSource))
)

// Emitter generates Go query wrappers. Its zero value is ready to use.
type Emitter struct{}

// categoryType is the Go type of one SQL type category.
type categoryType struct {
	// goType is the Go type.
	goType string

	// category is the SQL type category.
	category dialect.SQLTypeCategory
}

// field is one parameter or output column of a generated method.
type field struct {
	// Name is the Go name of the field or the argument, from the naming plan.
	Name string

	// Key is the parameter's bound name, or the column's SQL name.
	Key string

	// Value is the Go expression a parameter is bound from.
	Value string

	// Type is the Go type.
	Type string

	// Nullable reports a value that may be NULL, which Type holds behind a pointer.
	Nullable bool
}

// method is one generated query method.
type method struct {
	// Name is the method's name.
	Name string

	// SQL is the statement the method runs.
	SQL string

	// Params is the struct holding the parameters, or empty when each is an argument of its
	// own.
	Params string

	// ParamsArgument is the argument holding Params.
	ParamsArgument string

	// Row is the struct a returned row is read into, or empty for a statement.
	Row string

	// Parameters lists the method's parameters in binding order.
	Parameters []field

	// Columns lists the columns of a row, or is empty for a statement that returns none.
	Columns []field
}

// file supplies the template with the generated package and its query methods.
type file struct {
	// Header is the generated-code header line.
	Header string

	// Package is the package name.
	Package string

	// Receiver is the receiver of the Queries methods.
	Receiver string

	// Methods holds the query methods, sorted by name.
	Methods []method

	// UsesTime reports whether a method reads or binds a time.Time.
	UsesTime bool
}

// New returns the emitter.
//
// Returns *Emitter which is ready to emit.
func New() *Emitter {
	return &Emitter{}
}

// Reserve sets aside names that the generated file uses independently of the queries.
//
// Returns emit.Reservation which lists names the caller may modify.
func (*Emitter) Reserve(_ *dialect.Facts, _ *emit.Style) emit.Reservation {
	return emit.Reservation{
		Receiver:     receiver,
		Locals:       slices.Clone(locals),
		Imports:      slices.Clone(imports),
		Declarations: slices.Clone(declarations),
		Methods:      []string{"runner"},
		Files:        []string{fileName},
	}
}

// Emit generates one file holding a method per query, named by the request's naming plan.
//
// Takes request (*emit.Request) which carries the analysed queries and the naming plan.
//
// Returns []emit.GeneratedFile which holds the file.
// Returns error when the naming plan is incomplete, cancellation stops query emission, a
// query is unsupported or rendering or formatting fails.
func (*Emitter) Emit(ctx context.Context, request *emit.Request) ([]emit.GeneratedFile, error) {
	if request == nil || len(request.Naming.Queries) != len(request.Queries) {
		return nil, ErrNoNamingPlan
	}
	content := file{Header: request.Style.Header, Package: request.Package, Receiver: receiver, Methods: nil, UsesTime: false}
	for index, query := range request.Queries {
		if cause := context.Cause(ctx); cause != nil {
			return nil, cause
		}
		generated, err := newMethod(query, &request.Naming.Queries[index], &request.Dialect)
		if err != nil {
			return nil, err
		}
		content.UsesTime = content.UsesTime || usesTime(generated)
		content.Methods = append(content.Methods, generated)
	}
	slices.SortFunc(content.Methods, func(left, right method) int { return strings.Compare(left.Name, right.Name) })
	var buffer bytes.Buffer
	if err := fileTemplate.Execute(&buffer, content); err != nil {
		return nil, fmt.Errorf("rendering %s: %w", fileName, err)
	}
	formatted, err := format.Source(buffer.Bytes())
	if err != nil {
		return nil, fmt.Errorf("formatting %s: %w", fileName, err)
	}
	return []emit.GeneratedFile{{Name: fileName, Content: formatted}}, nil
}

// newMethod prepares a query's SQL, parameter bindings and result fields for emission.
//
// Takes query (*emit.AnalysedQuery) which supplies the SQL and types.
// Takes naming (*emit.QueryNaming) which supplies the Go names for query.
// Takes info (*dialect.Facts) which supplies the SQL rendering rules.
//
// Returns method which supplies data for the method template.
// Returns error when the query shape or types are unsupported, the naming plan is
// incomplete or SQL rendering fails.
func newMethod(query *emit.AnalysedQuery, naming *emit.QueryNaming, info *dialect.Facts) (method, error) {
	if err := checkShape(query, naming); err != nil {
		return method{}, err
	}
	parameters, err := parameterFields(query, naming, info)
	if err != nil {
		return method{}, err
	}
	columns, err := columnFields(query, naming)
	if err != nil {
		return method{}, err
	}
	renderer := &emit_kit.Renderer{}
	renderer.Query = query
	renderer.Quote = info.Quoting()
	renderer.Lists = info.Lists
	renderer.Form = emit_kit.ExecutionForm(info, query)
	renderer.Placeholders = info.Placeholders
	renderer.ListMode = emit_kit.ListExpand
	rendered, err := emit_kit.Render(query.Template, renderer)
	if err != nil {
		return method{}, fmt.Errorf("rendering %s: %w", query.Name, err)
	}
	return method{
		Name:           naming.Method,
		SQL:            rendered.SQL,
		Params:         naming.Params,
		ParamsArgument: naming.ParamsArgument,
		Row:            naming.Row,
		Parameters:     parameters,
		Columns:        columns,
	}, nil
}

// checkShape checks that the emitter can generate a method and any result row.
//
// Takes query (*emit.AnalysedQuery) which is the query.
// Takes naming (*emit.QueryNaming) which holds the names the plan chose for it.
//
// Returns error which wraps ErrUnsupported for a command other than many or exec, a
// shared row or an embedded table. A plan with the wrong number of parameter or column
// names returns an error wrapping ErrNoNamingPlan.
func checkShape(query *emit.AnalysedQuery, naming *emit.QueryNaming) error {
	if query.Command != emit.QueryCommandMany && query.Command != emit.QueryCommandExec {
		return fmt.Errorf("%w: %s uses the %s command", ErrUnsupported, query.Name, query.Command)
	}
	if naming.SharedRow || len(naming.Embeds) > 0 {
		return fmt.Errorf("%w: %s reads its rows into a shared or embedded struct", ErrUnsupported, query.Name)
	}
	if len(naming.ParameterFields) != len(query.Parameters) || len(naming.ColumnFields) != len(query.OutputColumns) {
		return fmt.Errorf("%w: the naming plan does not cover %s", ErrNoNamingPlan, query.Name)
	}
	return nil
}

// parameterFields describes the parameters of a query's method.
//
// Takes query (*emit.AnalysedQuery) which is the query.
// Takes naming (*emit.QueryNaming) which holds the names the plan chose for it.
// Takes info (*dialect.Facts) which gives the name each parameter is bound under.
//
// Returns []field which holds a field per parameter.
// Returns error when a parameter's type has no Go type.
func parameterFields(query *emit.AnalysedQuery, naming *emit.QueryNaming, info *dialect.Facts) ([]field, error) {
	fields := make([]field, 0, len(query.Parameters))
	for index := range query.Parameters {
		parameter := &query.Parameters[index]
		goType, err := goType(parameter.SQLType, parameter.Nullable)
		if err != nil {
			return nil, fmt.Errorf("%s parameter %s: %w", query.Name, parameter.Name, err)
		}
		name := naming.ParameterFields[index]
		value := name
		if naming.Params != "" {
			value = naming.ParamsArgument + "." + name
		}
		fields = append(fields, field{Name: name, Key: info.Placeholders.BoundName(parameter.Name), Value: value, Type: goType, Nullable: parameter.Nullable})
	}
	return fields, nil
}

// columnFields describes the columns of a query's row.
//
// Takes query (*emit.AnalysedQuery) which is the query.
// Takes naming (*emit.QueryNaming) which holds the names the plan chose for it.
//
// Returns []field which holds a field per column.
// Returns error when a column's type has no Go type.
func columnFields(query *emit.AnalysedQuery, naming *emit.QueryNaming) ([]field, error) {
	fields := make([]field, 0, len(query.OutputColumns))
	for index := range query.OutputColumns {
		column := &query.OutputColumns[index]
		goType, err := goType(column.SQLType, column.Nullable)
		if err != nil {
			return nil, fmt.Errorf("%s column %s: %w", query.Name, column.Name, err)
		}
		fields = append(fields, field{Name: naming.ColumnFields[index], Key: column.Name, Value: "", Type: goType, Nullable: column.Nullable})
	}
	return fields, nil
}

// goType returns the Go type of a SQL type.
//
// Takes sqlType (dialect.SQLType) which is the SQL type.
// Takes nullable (bool) which reports a value that may be NULL, held in a pointer.
//
// Returns string which is the Go type.
// Returns error which wraps ErrUnsupported when the emitter has no Go type for the
// category.
func goType(sqlType dialect.SQLType, nullable bool) (string, error) {
	index := slices.IndexFunc(goTypes, func(entry categoryType) bool { return entry.category == sqlType.Category })
	if index < 0 {
		return "", fmt.Errorf("%w: no Go type for %s", ErrUnsupported, sqlType.EngineName)
	}
	if nullable {
		return "*" + goTypes[index].goType, nil
	}
	return goTypes[index].goType, nil
}

// usesTime reports whether a method reads or binds a time.Time.
//
// Takes generated (method) which is the method.
//
// Returns bool which is true when one of its fields holds a time.
func usesTime(generated method) bool {
	holdsTime := func(entry field) bool { return strings.Contains(entry.Type, "time.Time") }
	return slices.ContainsFunc(generated.Parameters, holdsTime) || slices.ContainsFunc(generated.Columns, holdsTime)
}
