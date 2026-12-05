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

package generate

import (
	"bytes"
	"context"
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/gogen/models"
	"seagull.sh/seagull/internal/gomodel"
)

// Package generates models, queries and required shared or driver-specific helper files.
//
// The request is checked first. A nil request, one whose package name, header or prefixes
// generated code cannot carry, one holding a naming plan that does not fit it, and one
// whose names cannot be planned are refused with an error wrapping ErrInvalidRequest
// before anything is generated. Files with empty content are dropped, a blank line parts
// every two top-level declarations of each Go file when the style asks for current
// idioms, and every remaining file is prefixed with the style's header.
//
// Takes original (*emit.Request) which carries the package, schema, queries, type
// mappings, naming plan and style. Package does not change it, and a request without a
// naming plan is planned on a copy.
// Takes driver (*gogen.Driver) which describes the driver API the code calls.
//
// Returns []gomodel.GeneratedFile which holds the generated files in emission order.
// Returns error when the request is refused, any part fails to generate, or the context
// is done, wrapping the context's cause.
func Package(ctx context.Context, original *emit.Request, driver *gogen.Driver) ([]gomodel.GeneratedFile, error) {
	request, err := validateRequest(original)
	if err != nil {
		return nil, err
	}
	packageName := request.Package
	declarations := packageDeclarations{tables: gogen.LookupTables{}, queries: nil, qualifiers: nil, referenced: make(map[string]struct{})}

	files, err := models.GenerateWithReferences(ctx, request, declarations.referenced)
	if err != nil {
		return nil, fmt.Errorf("emitting models for %s: %w", packageName, err)
	}

	emission, err := gogen.NewPackagePlan(ctx, request, driver)
	if err != nil {
		return nil, err
	}
	queryFiles, err := emitQueries(ctx, emission, &declarations)
	if err != nil {
		return nil, fmt.Errorf("emitting queries for %s: %w", packageName, err)
	}
	files = append(files, queryFiles...)

	registry := &helpers.Registry{}
	helperPlan := *emission
	helperPlan.Vocabulary = emission.Vocabulary.WithHelperRegistry(registry)
	if len(request.Queries) > 0 {
		shared, err := sharedHelperFiles(ctx, &helperPlan)
		if err != nil {
			return nil, fmt.Errorf("emitting queries for %s: %w", packageName, err)
		}
		files = append(files, shared...)
	}
	querierFiles, err := querierFiles(ctx, emission, &declarations)
	if err != nil {
		return nil, err
	}
	files = append(files, querierFiles...)

	helperFiles, err := driverHelperFiles(ctx, &helperPlan, &declarations)
	if err != nil {
		return nil, err
	}
	files = append(files, helperFiles...)

	if request.Style.QueryNames.Enabled {
		declarations.referenced[request.Style.QueryNames.Function] = struct{}{}
		namesFile, namesErr := queryNamesFile(ctx, &helperPlan)
		if namesErr != nil {
			return nil, fmt.Errorf("emitting query names for %s: %w", packageName, namesErr)
		}
		files = append(files, namesFile)
	}

	return finishPackage(ctx, &helperPlan, files, helperFiles, declarations.referenced, registry)
}

// finishPackage adds the helper files the generated code turned out to refer to and
// prefixes every file with the style's header.
//
// Takes emission (*gogen.PackagePlan) which holds the request and the identifiers the
// files refer to.
// Takes files ([]gomodel.GeneratedFile) which hold the files generated so far, none of
// them empty.
// Takes driverFiles ([]gomodel.GeneratedFile) which may declare names used by private
// imports.
// Takes roots (map[string]struct{}) which lists names needed by the generated package.
// Takes registry (*helpers.Registry) which indexes helper declarations and their
// dependencies.
//
// Returns []gomodel.GeneratedFile which holds the package's files.
// Returns error when a helper cannot be generated or the context is done.
func finishPackage(ctx context.Context, emission *gogen.PackagePlan, files, driverFiles []gomodel.GeneratedFile,
	roots map[string]struct{}, registry *helpers.Registry,
) ([]gomodel.GeneratedFile, error) {
	request := emission.Request
	referenced := registry.References(roots)
	jsonFile, err := inlineJSONFile(ctx, emission, referenced)
	if err != nil {
		return nil, fmt.Errorf("emitting inline JSON helpers for %s: %w", request.Package, err)
	}
	conversionFile, err := convertStringsFile(ctx, emission, referenced)
	if err != nil {
		return nil, fmt.Errorf("emitting string conversions for %s: %w", request.Package, err)
	}
	nullFiles, err := inlineNullFiles(ctx, emission, referenced)
	if err != nil {
		return nil, fmt.Errorf("emitting the Null type for %s: %w", request.Package, err)
	}
	valueFiles, err := valueHelperFiles(ctx, emission, referenced, driverFiles)
	if err != nil {
		return nil, err
	}
	added := slices.Concat([]gomodel.GeneratedFile{jsonFile, conversionFile}, valueFiles, nullFiles)
	codecFile, err := jsonCodecFile(ctx, emission, registry.References(roots))
	if err != nil {
		return nil, fmt.Errorf("emitting the JSON codec for %s: %w", request.Package, err)
	}
	files = append(files, append(added, codecFile)...)
	rendered, err := registry.Render(files, roots)
	if err != nil {
		return nil, err
	}
	return applyHeader(rendered, request.Style.Header), nil
}

// valueHelperFiles renders the helpers that read and bind values the generated code
// refers to. They are the narrow-number scanner, the array scanner, the array literal
// writer and the required slice binder.
//
// Takes emission (*gogen.PackagePlan) which holds the request and the identifiers the
// files refer to.
// Takes referenced (map[string]struct{}) which lists names used by generated
// declarations.
// Takes driverFiles ([]gomodel.GeneratedFile) which may declare names used by private
// imports.
//
// Returns []gomodel.GeneratedFile which holds the helper files, or none.
// Returns error when a helper cannot be rendered or the context is done.
func valueHelperFiles(ctx context.Context, emission *gogen.PackagePlan, referenced map[string]struct{}, driverFiles []gomodel.GeneratedFile) ([]gomodel.GeneratedFile, error) {
	if err := stopped(ctx, "value helpers for "+emission.Request.Package); err != nil {
		return nil, err
	}
	bulkArguments := func(packageName string, vocabulary helpers.Vocabulary) (gomodel.GeneratedFile, error) {
		qualifier := bulkUnsafeQualifier(emission.Request.Naming.Interface, referenced, emission.Vocabulary.HelperRegistry(), driverFiles)
		return helpers.BulkArguments(packageName, vocabulary, qualifier)
	}
	helperFiles := []struct {
		render func(packageName string, vocabulary helpers.Vocabulary) (gomodel.GeneratedFile, error)
		what   string
		roots  []string
	}{
		{render: bulkArguments, roots: []string{gogen.SuffixBulkColumn, gogen.SuffixBulkPair, gogen.SuffixBulkIntegerText, gogen.SuffixBulkBindPage}, what: "the scalar argument helper"},
		{render: helpers.ScanText, roots: []string{gogen.SuffixParentText}, what: "the grouped text scanner"},
		{render: helpers.ScanNumbers, roots: []string{gogen.SuffixScanNumber}, what: "the number scanner"},
		{render: helpers.ScanArrays, roots: []string{gogen.SuffixScanArray}, what: "the array scanner"},
		{render: helpers.JSONLists, roots: []string{gogen.SuffixJSONList}, what: "the JSON list encoder"},
		{render: helpers.ArrayLiterals, roots: []string{gogen.SuffixArrayLiteral}, what: "the array literal writer"},
		{render: helpers.RequiredSlices, roots: []string{gogen.SuffixNonNil}, what: "the required slice binder"},
	}
	var files []gomodel.GeneratedFile
	for _, helper := range helperFiles {
		used := slices.ContainsFunc(helper.roots, func(suffix string) bool {
			_, found := referenced[emission.Vocabulary.Helper(suffix)]
			return found
		})
		if !used {
			continue
		}
		file, err := helper.render(emission.Request.Package, emission.Vocabulary)
		if err != nil {
			return nil, fmt.Errorf("emitting %s for %s: %w", helper.what, emission.Request.Package, err)
		}
		files = append(files, file)
	}
	return files, nil
}

// bulkUnsafeQualifier chooses an unsafe import name that avoids generated and driver
// declarations.
//
// Takes interfaceName (string) which names the generated querier interface.
// Takes referenced (map[string]struct{}) which lists names used by generated
// declarations.
// Takes registry (*helpers.Registry) which indexes helper declarations and their
// dependencies.
// Takes driverFiles ([]gomodel.GeneratedFile) which contains the driver-specific helper
// files.
//
// Returns string which names the unsafe import without colliding with generated
// identifiers.
func bulkUnsafeQualifier(interfaceName string, referenced map[string]struct{}, registry *helpers.Registry, driverFiles []gomodel.GeneratedFile) string {
	return goast.ClaimUnique("unsafe", make(map[string]int), func(candidate string) bool {
		if _, used := referenced[candidate]; used || candidate == interfaceName || registry.Declares(candidate) {
			return false
		}
		return !slices.ContainsFunc(driverFiles, func(file gomodel.GeneratedFile) bool {
			return bytes.Contains(file.Content, []byte(candidate))
		})
	})
}

// querierFiles generates the querier file and, when the naming plan names one, the file
// of the interface of the query methods.
//
// Takes emission (*gogen.PackagePlan) which holds the request, driver and retained query
// declarations.
// Takes declarations (*packageDeclarations) which collects declarations for the package.
//
// Returns []gomodel.GeneratedFile which holds the querier file, then the interface's
// file, which is empty when the plan names no interface.
// Returns error when either cannot be generated or the context is done.
func querierFiles(ctx context.Context, emission *gogen.PackagePlan, declarations *packageDeclarations) ([]gomodel.GeneratedFile, error) {
	request, driver := emission.Request, emission.Driver
	if err := stopped(ctx, "the querier for "+request.Package); err != nil {
		return nil, err
	}
	querierFile, err := emitkit.Querier(request.Package, driver.Querier, request.Style.ModernIdioms, declarations.referenced)
	if err != nil {
		return nil, fmt.Errorf("emitting querier for %s: %w", request.Package, err)
	}
	interfaceFile, err := querierInterface(ctx, emission, declarations)
	if err != nil {
		return nil, fmt.Errorf("emitting the query interface for %s: %w", request.Package, err)
	}
	return []gomodel.GeneratedFile{querierFile, interfaceFile}, nil
}

// driverHelperFiles generates the helper files the driver adds, and records the
// identifiers they refer to.
//
// Takes emission (*gogen.PackagePlan) which holds the request and the driver.
// Takes declarations (*packageDeclarations) which collects declarations for the package.
//
// Returns []gomodel.GeneratedFile which holds the driver's helper files, or none when the
// driver adds none.
// Returns error when a helper cannot be generated or the context is done.
func driverHelperFiles(ctx context.Context, emission *gogen.PackagePlan, declarations *packageDeclarations) ([]gomodel.GeneratedFile, error) {
	request := emission.Request
	if emission.Driver.Helpers == nil {
		return nil, nil
	}
	if err := stopped(ctx, "driver helpers for "+request.Package); err != nil {
		return nil, err
	}
	files, err := emission.Driver.Helpers.Helpers(emission, &declarations.tables, declarations.referenced)
	if err != nil {
		return nil, fmt.Errorf("emitting driver helpers for %s: %w", request.Package, err)
	}
	return files, nil
}

// stopped returns the error emitting reports once its context is done, the context's
// cause wrapped with what was being emitted.
//
// Takes emitting (string) which names what was being emitted.
//
// Returns error which wraps the context's cause, or nil while the context is live.
func stopped(ctx context.Context, emitting string) error {
	if cause := context.Cause(ctx); cause != nil {
		return fmt.Errorf("emitting %s: %w", emitting, cause)
	}
	return nil
}

// dropEmptyFiles removes the files with empty content, which a part returns when it
// generates nothing.
//
// Takes files ([]gomodel.GeneratedFile) which holds the candidate files.
//
// Returns []gomodel.GeneratedFile which holds the files with content, in order.
func dropEmptyFiles(files []gomodel.GeneratedFile) []gomodel.GeneratedFile {
	return slices.DeleteFunc(files, func(file gomodel.GeneratedFile) bool {
		return len(file.Content) == 0
	})
}

// applyHeader prefixes every file with the generated-file header followed by a blank
// line. An empty header leaves the files unchanged.
//
// Takes files ([]gomodel.GeneratedFile) which holds the generated files.
// Takes header (string) which is the header line, without a trailing newline.
//
// Returns []gomodel.GeneratedFile which holds the files with the header applied.
func applyHeader(files []gomodel.GeneratedFile, header string) []gomodel.GeneratedFile {
	if header == "" {
		return files
	}
	prefix := header + "\n\n"
	for index := range files {
		var content bytes.Buffer
		content.Grow(len(prefix) + len(files[index].Content))
		_, _ = content.WriteString(prefix)
		_, _ = content.Write(files[index].Content)
		files[index].Content = content.Bytes()
	}
	return files
}
