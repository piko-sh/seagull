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

package session

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/config"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_registry"
)

const (
	// DefaultDialect is the dialect a project without sgl.yaml uses unless the request's
	// override chooses another.
	DefaultDialect = "sqlite"

	// defaultDatabaseName names the database of a project without sgl.yaml.
	defaultDatabaseName = "playground"

	// defaultConfigTemplate is the configuration a project without sgl.yaml is given, filled
	// with the database name and the dialect. Parsing it applies sgl's own defaults.
	defaultConfigTemplate = "version: 1\ndatabases:\n  - name: %s\n    dialect: %s\n"

	// maxSettingsEntries is the most entries each of an override's collections, its struct
	// tags, package names and search path, may hold.
	maxSettingsEntries = 64

	// maxSettingsTextRunes is the longest text an override may hold in one of its strings or
	// in one entry of its collections.
	maxSettingsTextRunes = 256

	// playgroundMaxParseDepth is the deepest a statement may nest in the playground, however
	// deep sgl.yaml's dialect_options.max_parse_depth allows.
	playgroundMaxParseDepth = dialect_registry.DefaultMaxParseDepth

	// playgroundMaxTokensPerStatement is the most tokens one statement may hold in the
	// playground, however many sgl.yaml's dialect_options.max_tokens_per_statement allows.
	playgroundMaxTokensPerStatement = dialect_registry.DefaultMaxTokensPerStatement

	// playgroundMaxTypeParseDepth is the deepest a type name may nest in the playground,
	// however deep sgl.yaml's dialect_options.max_type_parse_depth allows.
	playgroundMaxTypeParseDepth = dialect.MaxTypeDepth

	// optionMaxParseDepth is the sgl.yaml key of the parse depth limit.
	optionMaxParseDepth = "max_parse_depth"

	// optionMaxStatementSize is the sgl.yaml key of the per-statement token limit.
	optionMaxStatementSize = "max_tokens_per_statement"

	// optionMaxTypeParseDepth is the sgl.yaml key of the type-name depth limit.
	optionMaxTypeParseDepth = "max_type_parse_depth"
)

// project is the configuration one run uses, built from the parsed sgl.yaml or sgl's
// defaults, with the request's overrides applied.
type project struct {
	// loaded is the whole configuration.
	loaded *config.Config

	// database is the database the run generates, the first in the configuration.
	database *config.Database

	// file is the configuration file's path in the request, or empty when the project has
	// none.
	file string

	// migrations is the cleaned migration directory.
	migrations string

	// queries is the cleaned query directory.
	queries string

	// warnings holds the configuration the playground cannot honour.
	warnings []string

	// skipFailingQueries generates the queries without an error of their own and leaves out
	// those with one, as sgl generate does.
	skipFailingQueries bool
}

// limitParser lowers each parser limit sgl.yaml raises above the playground's to the
// playground's, with a warning, so a project cannot make the analyser nest deeper or read
// longer statements than the playground's memory allows.
func (p *project) limitParser() {
	options := &p.database.DialectOptions
	p.limit(&options.MaxParseDepth, optionMaxParseDepth, playgroundMaxParseDepth)
	p.limit(&options.MaxTokensPerStatement, optionMaxStatementSize, playgroundMaxTokensPerStatement)
	p.limit(&options.MaxTypeParseDepth, optionMaxTypeParseDepth, playgroundMaxTypeParseDepth)
}

// limit lowers one parser limit to a maximum, warning that the playground did.
//
// Takes setting (*int) which is the configured limit, changed in place.
// Takes key (string) which is the limit's sgl.yaml key under dialect_options.
// Takes maximum (int) which is the playground's limit.
func (p *project) limit(setting *int, key string, maximum int) {
	if *setting <= maximum {
		return
	}
	p.warn("dialect_options.%s %d is above the playground's limit; the playground used %d", key, *setting, maximum)
	*setting = maximum
}

// validate checks the generated database once the overrides are applied. Parsing sgl.yaml
// checked the whole configuration, and the overrides change only this database, so it is
// checked alone, with the configuration's version and directives, rather than every
// database a second time.
//
// Returns error which wraps config.ErrInvalid and lists the problems found.
func (p *project) validate() error {
	generated := config.Config{
		Directives: p.loaded.Directives,
		Databases:  []config.Database{*p.database},
		Schema:     p.loaded.Schema,
		Version:    p.loaded.Version,
	}
	return generated.Validate()
}

// takes reports whether the database's dialect takes a dialect option, and warns that the
// playground leaves the option out when it does not.
//
// Takes key (string) which is the option's sgl.yaml key.
//
// Returns bool which is true when the dialect takes the option.
func (p *project) takes(key string) bool {
	if takesDialectOption(p.database.Dialect, key) {
		return true
	}
	p.warn("dialect_options.%s does not apply to %s; the playground left it out", key, p.database.Dialect)
	return false
}

// warn records configuration the playground cannot honour.
//
// Takes format (string) which describes it.
// Takes arguments (...any) which fill the description.
func (p *project) warn(format string, arguments ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf(format, arguments...))
}

// sourcePath resolves a diagnostic against the declared schema, queries and migrations.
//
// Takes finding (*seagull.SourceError) which identifies the input and its filename.
//
// Returns string which is the path shown for the diagnostic.
func (p *project) sourcePath(finding *seagull.SourceError) string {
	if finding.Filename == "" {
		return p.file
	}
	switch finding.Origin {
	case seagull.OriginMigration:
		return path.Join(p.migrations, finding.Filename)
	case seagull.OriginQuery:
		return path.Join(p.queries, finding.Filename)
	case seagull.OriginSchema:
		return strings.TrimPrefix(finding.Filename, schemaRoot+"/")
	default:
		return finding.Filename
	}
}

// migrationPath maps a migration's file name back to the path the request gave it.
//
// Takes files (map[string]string) which maps cleaned paths to contents.
// Takes filename (string) which is the migration's file name.
//
// Returns string which is the request path, or filename when no file matches.
func (p *project) migrationPath(files map[string]string, filename string) string {
	candidate := path.Join(p.migrations, filename)
	if _, found := files[candidate]; found {
		return candidate
	}
	return filename
}

// queryPath maps a query file's name back to the path the request gave it.
//
// Takes files (map[string]string) which maps cleaned paths to contents.
// Takes filename (string) which is the query file's name.
//
// Returns string which is the request path, or filename when no file matches.
func (p *project) queryPath(files map[string]string, filename string) string {
	candidate := path.Join(p.queries, filename)
	if _, found := files[candidate]; found {
		return candidate
	}
	return filename
}

// view describes the effective configuration for the response.
//
// Returns *ConfigView which describes the configuration the run used.
func (p *project) view() *ConfigView {
	warnings := p.warnings
	if warnings == nil {
		warnings = []string{}
	}
	settings := &p.database.Go
	options := &p.database.DialectOptions
	return &ConfigView{
		File:               p.file,
		Database:           p.database.Name,
		Dialect:            p.database.Dialect,
		Driver:             settings.Driver,
		Package:            settings.Package,
		SchemaPath:         p.database.SchemaPath,
		ExternalSchemas:    p.database.ExternalSchemas,
		Migrations:         p.migrations,
		Queries:            p.queries,
		Warnings:           warnings,
		SearchPath:         nonNil(slices.Clone(options.SearchPath)),
		StructTags:         nonNilMap(settings.StructTags),
		PackageNames:       nonNilMap(settings.Types.PackageNames),
		GroupByUseNulls:    cloneFlag(options.GroupByUseNulls),
		ANSIQuotes:         cloneFlag(options.ANSIQuotes),
		InterfaceName:      settings.Interface.Name,
		JSONCase:           settings.JSONTags.Case,
		Prepared:           settings.Prepared,
		SkipFailingQueries: p.skipFailingQueries,
		NonNullElements:    settings.Types.NonNullElements,
		KeepStars:          settings.KeepStars,
		Interface:          settings.Interface.Enabled,
		JSONOmitEmpty:      settings.JSONTags.OmitEmpty,
		JSONOmit:           settings.JSONTags.Omit,
		EmptySlices:        settings.EmptySlices,
		DocComments:        settings.DocComments,
		ReuseModels:        settings.ReuseModels,
		AlignFields:        settings.AlignFields,
		WrapErrors:         settings.WrapErrors,
	}
}

// resolveProject applies request overrides to the project configuration or sgl defaults.
//
// Parser limits above the playground maximum are lowered with a warning.
//
// Takes files (map[string]string) which maps cleaned paths to contents.
// Takes request (Request) which supplies database settings and the generation policy.
//
// Returns *project which is ready to assemble.
// Returns error when overrides exceed a playground limit, the configuration is invalid or
// a SQL input path escapes the project.
func resolveProject(files map[string]string, request Request) (*project, error) {
	resolved, err := loadProject(files)
	if err != nil {
		return nil, err
	}
	if err := resolved.applySettings(request.Settings); err != nil {
		return nil, fmt.Errorf("the playground's settings: %w", err)
	}
	database := resolved.database
	resolved.skipFailingQueries = request.SkipFailingQueries
	resolved.limitParser()
	if err := resolved.validate(); err != nil {
		return nil, fmt.Errorf("the playground's settings: %w", err)
	}

	if database.SchemaPath != "" {
		database.SchemaPath, err = projectPath(database, "schema_path", database.SchemaPath, "a file or directory")
		if err != nil {
			return nil, err
		}
	}
	if database.ExternalSchemas != "" {
		database.ExternalSchemas, err = projectPath(database, "external_schemas", database.ExternalSchemas, "a file or directory")
		if err != nil {
			return nil, err
		}
	}
	resolved.migrations, err = projectPath(database, "migrations", database.Migrations, "a directory")
	if err != nil {
		return nil, err
	}
	resolved.queries, err = projectPath(database, "queries", database.Queries, "a directory")
	if err != nil {
		return nil, err
	}
	return resolved, nil
}

// loadProject parses the project's configuration file, or sgl's defaults when it has
// none, and notes what the playground ignores.
//
// Takes files (map[string]string) which maps cleaned paths to contents.
//
// Returns *project which holds the configuration, before overrides.
// Returns error when the configuration is invalid.
func loadProject(files map[string]string) (*project, error) {
	file, content := findConfig(files)
	if file == "" {
		content = fmt.Sprintf(defaultConfigTemplate, defaultDatabaseName, DefaultDialect)
	}
	loaded, err := config.Parse([]byte(content), path.Ext(file) == ".json")
	if err != nil {
		if file == "" {
			return nil, fmt.Errorf("the default configuration: %w", err)
		}
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	resolved := &project{loaded: loaded, database: &loaded.Databases[0], file: file, migrations: "", queries: "", warnings: nil, skipFailingQueries: false}
	if len(loaded.Databases) > 1 {
		resolved.warn("%s declares %d databases; the playground generates the first, %q", file, len(loaded.Databases), resolved.database.Name)
	}
	if resolved.database.SchemaFrom != "" {
		resolved.warn("database %q: schema_from is ignored; the playground builds the schema from the migrations", resolved.database.Name)
	}
	return resolved, nil
}

// findConfig finds the configuration file at the project's root.
//
// Takes files (map[string]string) which maps cleaned paths to contents.
//
// Returns file (string) which is the file's path, or empty when there is none.
// Returns content (string) which is its content.
func findConfig(files map[string]string) (file, content string) {
	for _, name := range config.FileNames() {
		if content, found := files[name]; found {
			return name, content
		}
	}
	return "", ""
}

// projectPath cleans a configured path and checks it lies inside the project.
//
// Takes database (*config.Database) which names the database, for messages.
// Takes key (string) which is the configuration key, for messages.
// Takes name (string) which is the configured path.
// Takes kind (string) which describes the expected input.
//
// Returns string which is the cleaned, slash-separated directory.
// Returns error when the directory is absolute or escapes the project.
func projectPath(database *config.Database, key, name, kind string) (string, error) {
	cleaned := path.Clean(strings.ReplaceAll(name, `\`, "/"))
	if !fs.ValidPath(cleaned) {
		return "", fmt.Errorf("database %q: %s %q must be %s inside the project", database.Name, key, name, kind)
	}
	return cleaned, nil
}

// nonNilMap copies a map of strings, or returns an empty one in place of nil, so it
// encodes as {} and shares nothing with the configuration.
//
// Takes values (map[string]string) which is copied.
//
// Returns map[string]string which is never nil.
func nonNilMap(values map[string]string) map[string]string {
	copied := make(map[string]string, len(values))
	maps.Copy(copied, values)
	return copied
}

// cloneFlag copies an optional flag, so the view shares nothing with the configuration.
//
// Takes value (*bool) which is copied.
//
// Returns *bool which is a fresh copy, or nil.
func cloneFlag(value *bool) *bool {
	if value == nil {
		return nil
	}
	return new(*value)
}
