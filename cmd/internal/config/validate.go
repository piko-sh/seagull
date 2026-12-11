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

package config

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/drivername"
	"seagull.sh/seagull/sdk/migrate"
)

const (
	// parentPathComponent names a parent directory.
	parentPathComponent = ".."

	// maxReportedProblems is how many problems one error lists, and the rest are counted.
	maxReportedProblems = 50

	// maxNamedDatabases is how many databases one problem names, and the rest are counted.
	maxNamedDatabases = 8

	// problemIndent starts each problem on its own line under the error's first line.
	problemIndent = "\n  "
)

// problemList collects the problems a check finds, keeping the first maxReportedProblems
// and counting the rest, so a configuration with thousands of mistakes still yields an
// error of bounded size.
type problemList struct {
	// kept holds the problems that are reported, in the order they were found.
	kept []string

	// omitted counts the problems found after the list was full.
	omitted int
}

// newProblemList creates an empty problem list.
//
// Returns *problemList which holds no problems.
func newProblemList() *problemList {
	return &problemList{kept: nil, omitted: 0}
}

// add records problems, keeping them while the list has room and counting them after.
//
// Takes problems (...string) which are recorded in order.
func (list *problemList) add(problems ...string) {
	room := max(maxReportedProblems-len(list.kept), 0)
	kept := min(room, len(problems))
	list.kept = append(list.kept, problems[:kept]...)
	list.omitted += len(problems) - kept
}

// empty reports whether no problem was recorded.
//
// Returns bool which is true when the list holds nothing and counted nothing.
func (list *problemList) empty() bool {
	return len(list.kept) == 0 && list.omitted == 0
}

// text lists the kept problems one per line, then how many more were found.
//
// Returns string which holds the problems separated by problemIndent.
func (list *problemList) text() string {
	lines := list.kept
	if list.omitted > 0 {
		lines = append(slices.Clip(lines), fmt.Sprintf("and %d more %s", list.omitted, plural(list.omitted, "problem", "problems")))
	}
	return strings.Join(lines, problemIndent)
}

// outputDirectory is one go.out directory and the databases that write to it.
type outputDirectory struct {
	// path is the directory, cleaned.
	path string

	// components splits path into its root and its elements, so a directory sorts directly
	// before every directory inside it.
	components []string

	// databases names the databases that write to the directory, in configuration order.
	databases []string
}

// Validate checks the configuration for mistakes that decoding cannot catch.
//
// Returns error which wraps ErrInvalid and lists the problems found, the first
// maxReportedProblems of them followed by a count of the rest.
func (c *Config) Validate() error {
	return c.validate("", false)
}

// validate checks the configuration after decoding.
//
// A configuration exceeding MaxDatabases fails before individual databases are checked.
//
// Takes directory (string) which locates relative output paths for diagnostics, or is
// empty.
// Takes analysisOnly (bool) which limits validation to SQL analysis settings.
//
// Returns error which wraps ErrInvalid and lists the problems found, or is nil on
// success.
func (c *Config) validate(directory string, analysisOnly bool) error {
	if len(c.Databases) > MaxDatabases {
		return fmt.Errorf("%w: databases: %d databases are more than the %d one configuration may declare", ErrInvalid, len(c.Databases), MaxDatabases)
	}
	problems := newProblemList()
	if c.Version != CurrentVersion {
		problems.add(fmt.Sprintf("version %d is not supported (the supported version is %d)", c.Version, CurrentVersion))
	}
	problems.add(c.directiveProblems()...)
	if len(c.Databases) == 0 {
		problems.add("databases: at least one database is required")
	}
	seen := make(map[string]bool, len(c.Databases))
	for index := range c.Databases {
		database := &c.Databases[index]
		label := databaseLabel(index, database)
		if seen[database.Name] {
			problems.add(fmt.Sprintf("%s: the name is used more than once", label))
		}
		seen[database.Name] = true
		for _, problem := range c.databaseProblems(database, analysisOnly) {
			problems.add(label + ": " + problem)
		}
	}
	if !analysisOnly {
		problems.add(validateOutputDirectories(c.Databases, directory)...)
	}
	if problems.empty() {
		return nil
	}
	return fmt.Errorf("%w:%s%s", ErrInvalid, problemIndent, problems.text())
}

// directiveProblems checks each configured directive prefix.
//
// Returns []string which identifies invalid entries by their positions in
// directives.prefixes.
func (c *Config) directiveProblems() []string {
	chosen := c.Preset(&Database{})
	var problems []string
	for _, problem := range chosen.Problems() {
		if strings.HasPrefix(problem.Field, directivesField) {
			problems = append(problems, problem.Describe(presetKey(problem.Field)))
		}
	}
	return problems
}

// databaseProblems checks one database and names invalid settings by their sgl.yaml keys.
//
// Takes database (*Database) which supplies the settings.
// Takes analysisOnly (bool) which limits validation to SQL analysis settings.
//
// Returns []string which lists the configuration problems.
func (c *Config) databaseProblems(database *Database, analysisOnly bool) []string {
	var problems []string
	if database.Name == "" {
		problems = append(problems, "name is required")
	}
	if database.SchemaPath != "" && database.SchemaFrom != "" {
		problems = append(problems, "schema_path and schema_from cannot be used together")
	}
	problems = append(problems, externalSchemaProblems(database)...)
	if database.Dialect == "" {
		problems = append(problems, "dialect is required")
	}
	if analysisOnly {
		for index, override := range database.Go.Types.Overrides {
			if override.NonNullElements != nil {
				override.StructTags = nil
				problems = append(problems, validateOverride(index, override)...)
			}
		}
	} else {
		problems = append(problems, c.generationProblems(database)...)
	}
	for index := range database.CustomFunctions {
		problems = append(problems, customFunctionProblems(index, &database.CustomFunctions[index])...)
	}
	return problems
}

// generationProblems checks settings used for code generation and migration runs.
//
// Takes database (*Database) which supplies the configuration.
//
// Returns []string which lists the problems in the configuration.
func (c *Config) generationProblems(database *Database) []string {
	var problems []string
	if problem := seagull.CheckPackageName(database.Go.Package); problem != nil {
		problems = append(problems, problem.Describe("go.package"))
	}
	if !drivername.Valid(database.Go.Driver) {
		problems = append(problems, fmt.Sprintf("go.driver %q is not a driver name such as database/sql, pgx or clickhouse", database.Go.Driver))
	}
	var mode migrate.LockMode
	if database.Migrate.Lock != "" && mode.UnmarshalText([]byte(database.Migrate.Lock)) != nil {
		problems = append(problems, fmt.Sprintf("migrate.lock %q must be one of %s", database.Migrate.Lock, strings.Join(migrate.LockModeNames(), ", ")))
	}
	if database.Seeds != "" && filepath.Clean(database.Seeds) == filepath.Clean(database.Migrations) {
		problems = append(problems, fmt.Sprintf("seeds %q is the migrations directory, but seeds and migrations need directories of their own "+
			"because a seed is named as a migration without its direction", database.Seeds))
	}
	for _, problem := range migrate.CheckNames(database.Migrate.Namespace, database.Migrate.HistoryTable) {
		key := "migrate.namespace"
		if problem.Field == "HistoryTable" {
			key = "migrate.history_table"
		}
		problems = append(problems, problem.Describe(key))
	}
	problems = append(problems, c.presetProblems(database)...)
	for index, override := range database.Go.Types.Overrides {
		problems = append(problems, validateOverride(index, override)...)
	}
	return problems
}

// validateOutputDirectories checks that no two databases write generated code to the same
// go.out directory, or to one inside another. Generation prunes the files it no longer
// produces, so a shared directory would lose one database's code to the other's.
//
// It reports one problem per shared directory, naming every database that writes to it,
// and one per directory inside another, naming the nearest enclosing one. Sorting the
// directories by their elements puts each one directly before those inside it, so the
// check takes O(n log n) comparisons rather than one per pair.
//
// Takes databases ([]Database) which are checked.
// Takes directory (string) which the messages name go.out directories relative to, or is
// empty.
//
// Returns []string which describes each overlap.
func validateOutputDirectories(databases []Database, directory string) []string {
	return outputDirectoryProblems(databases, directory, nil)
}

// outputDirectoryProblems finds shared or nested output directories.
//
// Takes databases ([]Database) which lists the configured databases.
// Takes directory (string) which locates relative paths for diagnostics, or is empty.
// Takes comparisons (*int) which receives the comparison count when non-nil.
//
// Returns []string which describes each overlap.
func outputDirectoryProblems(databases []Database, directory string, comparisons *int) []string {
	byPath := make(map[string]*outputDirectory, len(databases))
	ordered := make([]*outputDirectory, 0, len(databases))
	for index := range databases {
		path := filepath.Clean(databases[index].Go.Out)
		entry, found := byPath[path]
		if !found {
			entry = &outputDirectory{path: path, components: pathComponents(path), databases: nil}
			byPath[path] = entry
			ordered = append(ordered, entry)
		}
		entry.databases = append(entry.databases, databases[index].Name)
	}
	var problems []string
	for _, entry := range ordered {
		if len(entry.databases) > 1 {
			problems = append(problems, sharedOutputProblem(entry, directory))
		}
	}
	return append(problems, nestedOutputProblems(ordered, directory, comparisons)...)
}

// sharedOutputProblem describes a go.out directory several databases write to.
//
// Takes entry (*outputDirectory) which is the directory and its databases.
// Takes directory (string) which the message names the directory relative to, or is
// empty.
//
// Returns string which names the databases and the directory.
func sharedOutputProblem(entry *outputDirectory, directory string) string {
	verb := "all write"
	if len(entry.databases) == 2 {
		verb = "both write"
	}
	return fmt.Sprintf("databases %s %s generated code to go.out %q; give each database its own go.out",
		quotedNames(entry.databases), verb, displayPath(entry.path, directory))
}

// nestedOutputProblems describes each go.out directory that lies inside another.
//
// Takes entries ([]*outputDirectory) which are the distinct directories, in configuration
// order, and are not changed.
// Takes directory (string) which the messages name directories relative to, or is empty.
// Takes comparisons (*int) which counts the comparisons between directories, or is nil.
//
// Returns []string which holds one problem per nested directory, naming the nearest
// directory that holds it.
func nestedOutputProblems(entries []*outputDirectory, directory string, comparisons *int) []string {
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(left, right *outputDirectory) int {
		countComparison(comparisons)
		return slices.Compare(left.components, right.components)
	})
	var problems []string
	var enclosing []*outputDirectory
	for _, entry := range sorted {
		for len(enclosing) > 0 && !isBelowCounted(entry.components, enclosing[len(enclosing)-1].components, comparisons) {
			enclosing = enclosing[:len(enclosing)-1]
		}
		if len(enclosing) > 0 {
			outer := enclosing[len(enclosing)-1]
			problems = append(problems, fmt.Sprintf("database %q go.out %q is inside database %q go.out %q; generated-code directories must not overlap",
				entry.databases[0], displayPath(entry.path, directory), outer.databases[0], displayPath(outer.path, directory)))
		}
		enclosing = append(enclosing, entry)
	}
	return problems
}

// displayPath names a cleaned path for a message, relative to directory when it lies
// inside it, as the configuration file would spell it, and otherwise as it is.
//
// Takes path (string) which is the cleaned path.
// Takes directory (string) which is the configuration file's directory, or empty.
//
// Returns string which is the path to print, with forward slashes.
func displayPath(path, directory string) string {
	if directory != "" && (path == filepath.Clean(directory) || isInside(path, filepath.Clean(directory))) {
		if relative, err := filepath.Rel(directory, path); err == nil {
			return filepath.ToSlash(relative)
		}
	}
	return filepath.ToSlash(path)
}

// externalSchemaProblems finds overlaps between external_schemas and other SQL inputs.
//
// Keeping the paths separate prevents migrations from running external DDL and analysis
// from reading the same file twice.
//
// Takes database (*Database) which supplies the paths.
//
// Returns []string which lists overlaps with migrations, queries or schema_path.
func externalSchemaProblems(database *Database) []string {
	if database.ExternalSchemas == "" {
		return nil
	}
	external := filepath.Clean(database.ExternalSchemas)
	var problems []string
	for _, other := range []struct{ key, path string }{
		{key: "migrations", path: database.Migrations},
		{key: "queries", path: database.Queries},
		{key: "schema_path", path: database.SchemaPath},
	} {
		if other.path == "" {
			continue
		}
		cleaned := filepath.Clean(other.path)
		var relation string
		switch {
		case external == cleaned:
			relation = "is the same path as"
		case isInside(external, cleaned):
			relation = "is inside"
		case isInside(cleaned, external):
			relation = "contains"
		default:
			continue
		}
		problems = append(problems, fmt.Sprintf("external_schemas %q %s %s %q; keep analysis-only schemas in a path of "+
			"their own so they are never run as migrations, read as queries or replayed twice",
			database.ExternalSchemas, relation, other.key, other.path))
	}
	return problems
}

// isInside reports whether a cleaned path lies below another cleaned path.
//
// Takes inner (string) which is the candidate subdirectory.
// Takes outer (string) which is the candidate parent.
//
// Returns bool which is true when inner is strictly below outer.
func isInside(inner, outer string) bool {
	relative, err := filepath.Rel(outer, inner)
	if err != nil || relative == "." || filepath.IsAbs(relative) {
		return false
	}
	return relative != parentPathComponent && !strings.HasPrefix(relative, parentPathComponent+string(filepath.Separator))
}

// presetProblems checks the generation preset, excluding project-wide directive prefixes.
//
// Takes database (*Database) which supplies the preset settings.
//
// Returns []string which identifies invalid settings by their sgl.yaml keys.
func (c *Config) presetProblems(database *Database) []string {
	chosen := c.Preset(database)
	var problems []string
	for _, problem := range chosen.Problems() {
		if !strings.HasPrefix(problem.Field, directivesField) {
			problems = append(problems, problem.Describe(presetKey(problem.Field)))
		}
	}
	return problems
}

// validateOverride checks one type override.
//
// Takes index (int) which locates the override.
// Takes override (Override) which is checked.
//
// Returns []string which describes each problem.
func validateOverride(index int, override Override) []string {
	declared := seagull.TypeOverride{SQLTypeName: override.SQL, Column: override.Column, GoName: override.Go, GoPackage: "", NonNullElements: override.NonNullElements, StructTags: override.StructTags}
	refused := seagull.CheckTypeOverride(&declared)
	problems := make([]string, 0, len(refused))
	for _, problem := range refused {
		path := fmt.Sprintf("go.types.overrides[%d]", index)
		if problem.Field == "" {
			problems = append(problems, path+": "+problem.Rule)
			continue
		}
		path += "." + fieldKey(reflect.TypeFor[Override](), problem.Field)
		problems = append(problems, problem.Describe(path))
	}
	return problems
}

// customFunctionProblems checks one configured SQL function.
//
// Takes index (int) which identifies the declaration in custom_functions.
// Takes function (*CustomFunction) which supplies the declaration.
//
// Returns []string which lists problems by configuration key.
func customFunctionProblems(index int, function *CustomFunction) []string {
	declared := function.Library()
	refused := seagull.CheckCustomFunction(&declared)
	problems := make([]string, 0, len(refused))
	for _, problem := range refused {
		key := fieldKey(reflect.TypeFor[CustomFunction](), problem.Field)
		problems = append(problems, problem.Describe(fmt.Sprintf("custom_functions[%d].%s", index, key)))
	}
	return problems
}

// databaseLabel names a database in a problem by its name, or by its position when it has
// none.
//
// Takes index (int) which is the database's position in the configuration.
// Takes database (*Database) which is named.
//
// Returns string which reads like database "app" or databases[2].
func databaseLabel(index int, database *Database) string {
	if database.Name != "" {
		return fmt.Sprintf("database %q", database.Name)
	}
	return fmt.Sprintf("databases[%d]", index)
}

// quotedNames lists names for a message, quoted, naming at most maxNamedDatabases and
// counting the rest.
//
// Takes names ([]string) which holds at least two names.
//
// Returns string which reads like "a", "b" and "c", or "a", "b" and 7 more.
func quotedNames(names []string) string {
	shown := min(len(names), maxNamedDatabases)
	quoted := make([]string, 0, shown)
	for _, name := range names[:shown] {
		quoted = append(quoted, strconv.Quote(name))
	}
	if rest := len(names) - shown; rest > 0 {
		return strings.Join(quoted, ", ") + fmt.Sprintf(" and %d more", rest)
	}
	return strings.Join(quoted[:shown-1], ", ") + " and " + quoted[shown-1]
}

// pathComponents splits a cleaned path into its root and its elements. The root is the
// volume and separator of an absolute path, or for a relative path the run of ".."
// elements it starts with, so two paths have the same root exactly when one can lie
// inside the other.
//
// Takes path (string) which is a cleaned path.
//
// Returns []string which holds the root, then each element.
func pathComponents(path string) []string {
	separator := string(filepath.Separator)
	volume := filepath.VolumeName(path)
	rest := path[len(volume):]
	root := volume
	if afterSeparator, absolute := strings.CutPrefix(rest, separator); absolute {
		root += separator
		rest = afterSeparator
	}
	elements := strings.Split(rest, separator)
	parents := 0
	for parents < len(elements) && elements[parents] == parentPathComponent {
		parents++
	}
	components := []string{root + strings.Repeat(parentPathComponent+separator, parents)}
	for _, element := range elements[parents:] {
		if element != "" && element != "." {
			components = append(components, element)
		}
	}
	return components
}

// isBelowCounted tests for a strict subdirectory and counts the comparison.
//
// Takes inner ([]string) which lists the candidate subdirectory components.
// Takes outer ([]string) which lists the parent path components.
// Takes comparisons (*int) which receives the comparison count when non-nil.
//
// Returns bool which reports whether inner lies strictly below outer.
func isBelowCounted(inner, outer []string, comparisons *int) bool {
	countComparison(comparisons)
	return isBelow(inner, outer)
}

// countComparison increments the optional comparison counter.
//
// Takes comparisons (*int) which holds the counter, or is nil.
func countComparison(comparisons *int) {
	if comparisons != nil {
		*comparisons++
	}
}

// isBelow reports whether a path's components continue another's, so the path lies inside
// the other.
//
// Takes inner ([]string) which are the candidate subdirectory's components.
// Takes outer ([]string) which are the candidate parent's components.
//
// Returns bool which is true when inner is strictly below outer.
func isBelow(inner, outer []string) bool {
	return len(inner) > len(outer) && slices.Equal(inner[:len(outer)], outer)
}

// plural chooses the form of a word for a count.
//
// Takes count (int) which is the count.
// Takes one (string) which is the form for a count of one.
// Takes many (string) which is the form for any other count.
//
// Returns string which is the form to use.
func plural(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}
