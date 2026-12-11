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

package cli

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing/fstest"

	"piko.sh/safedisk"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/config"
	"seagull.sh/seagull/cmd/sgl/internal/redact"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/schema/schema_source_files"
	"seagull.sh/seagull/sdk/schema/schema_source_postgres"
	"seagull.sh/seagull/sdk/schema/schema_source_sqlite"
)

const (
	// goModFile is the name of a Go module's definition file.
	goModFile = "go.mod"

	// maxGoModPrefixBytes is how much of a go.mod sgl reads to find its module path.
	maxGoModPrefixBytes = 64 << 10
)

// session is one database ready for generation, holding its dialect, its generator, the
// input it reads, and any connection the schema source holds open.
type session struct {
	// dialect is the database's dialect.
	dialect dialect.Dialect

	// info describes the selected dialect.
	info *dialect.Facts

	// generator generates and vets the database's queries.
	generator *seagull.Generator

	// database is the configured database.
	database *config.Database

	// connection is the live database a schema source reads, or nil.
	connection *sql.DB

	// input names the migrations and queries.
	input seagull.Input
}

// Close releases the live database a schema source holds.
//
// Returns error when the connection cannot be closed.
func (s *session) Close() error {
	if s.connection == nil {
		return nil
	}
	return s.connection.Close()
}

// sessionOptions adjusts how a session is opened.
type sessionOptions struct {
	// schemaDSN, when set, builds the catalogue from this live database instead of the
	// configured schema source.
	schemaDSN string

	// migrationsOnly builds the catalogue from migrations even when a schema source is
	// configured.
	migrationsOnly bool
}

// openSession opens one validated database with the schema the command selects.
//
// Takes loaded (*project) which holds the configuration.
// Takes database (*config.Database) which is the database.
// Takes options (sessionOptions) which adjust the session.
//
// Returns *session which the caller must release with Close.
// Returns error when the configuration is invalid or a SQL input cannot be opened.
func (inv *invocation) openSession(ctx context.Context, loaded *project, database *config.Database, options sessionOptions) (*session, error) {
	assembled, err := inv.assembledDatabase(loaded, database)
	if err != nil {
		return nil, err
	}
	built := assembled.dialect

	input, inputErr := inv.sessionInput(loaded, database, !options.migrationsOnly)
	if inputErr != nil {
		return nil, inputErr
	}
	opened := &session{dialect: built, info: assembled.info, generator: assembled.generator, database: database, connection: nil, input: input}
	schemaDSN, schemaDirectory, err := inv.schemaConnection(loaded, database, options)
	if err != nil {
		return nil, err
	}
	switch {
	case schemaDSN != "":
		if err := inv.openSchemaSource(ctx, opened, assembled.info, anchorDSN(assembled.info.Family, schemaDSN, schemaDirectory)); err != nil {
			return nil, err
		}
	case database.SchemaPath != "" && !options.migrationsOnly:
		source, err := inv.declaredSource(loaded, database, built)
		if err != nil {
			return nil, err
		}
		opened.generator, err = assembled.generator.WithSchemaSource(source, []string{}...)
		if err != nil {
			return nil, usageError("database %q: %w", database.Name, err)
		}
	default:
		if err := inv.requireMigrationDirectory(loaded, database); err != nil {
			return nil, err
		}
	}
	return opened, nil
}

// declaredSource opens the SQL schema file or directory named by schema_path.
//
// Takes loaded (*project) which locates the configuration.
// Takes database (*config.Database) which identifies the declared schema.
// Takes built (dialect.Dialect) which replays the SQL.
//
// Returns seagull.SchemaSourcePort which supplies the declared DDL.
// Returns error when the configured location cannot be found.
func (inv *invocation) declaredSource(loaded *project, database *config.Database, built dialect.Dialect) (seagull.SchemaSourcePort, error) {
	if _, err := os.Stat(database.SchemaPath); err != nil {
		return nil, usageError("database %q: schema_path %s in %s: %w", database.Name, inv.display(database.SchemaPath), inv.display(loaded.path), err)
	}
	root, name := schemaFileLocation(database.SchemaPath)
	return schema_source_files.New(os.DirFS(root), name, built), nil
}

// schemaFileLocation splits a configured absolute path for io/fs. Scripts retain their
// path from the volume root so diagnostics can locate them even when a query has the same
// filename.
//
// Takes name (string) which is the resolved schema_path.
//
// Returns root (string) which is the volume root.
// Returns file (string) which is the slash-separated path within root.
func schemaFileLocation(name string) (root, file string) {
	root = filepath.VolumeName(name) + string(filepath.Separator)
	file = strings.TrimPrefix(filepath.Clean(name), root)
	return root, cmp.Or(filepath.ToSlash(file), ".")
}

// openSchemaSource connects a session to the live database its catalogue is built from,
// and binds the session's generator to read it.
//
// Takes opened (*session) which receives the connection and the generator.
// Takes info (*dialect.Facts) which describes the selected dialect.
// Takes schemaDSN (string) which is the live database, anchored to the configuration.
//
// Returns error when the source cannot connect or the generator cannot be built, and the
// connection is closed then.
func (inv *invocation) openSchemaSource(ctx context.Context, opened *session, info *dialect.Facts, schemaDSN string) error {
	built, database := opened.dialect, opened.database
	if err := inv.requireSchemaFile(info.Family, schemaDSN); err != nil {
		return err
	}
	source, connection, err := inv.schemaSource(ctx, database, built, info.Family, schemaDSN)
	if err != nil {
		return err
	}
	opened.connection = connection
	tables := bookkeepingTables(database, info, inv.settings.backends)
	if tables == nil {
		tables = []string{}
	}
	opened.generator, err = opened.generator.WithSchemaSource(source, tables...)
	if err != nil {
		return errors.Join(usageError("database %q: %w", database.Name, err), opened.Close())
	}
	return nil
}

// schemaConnection chooses the live database a session builds its catalogue from, which
// is the one the command names, or the configured schema_from unless the session reads
// only the migrations.
//
// Takes loaded (*project) which holds the configuration file's location.
// Takes database (*config.Database) which holds schema_from.
// Takes options (sessionOptions) which hold the command's choice.
//
// Returns dsn (string) which is the connection string, or empty for the migrations.
// Returns directory (string) which a relative SQLite file in it is relative to.
// Returns err (error) which is a usage error when schema_from names a variable that is
// not set.
func (inv *invocation) schemaConnection(loaded *project, database *config.Database, options sessionOptions) (dsn, directory string, err error) {
	if options.schemaDSN != "" || options.migrationsOnly {
		return options.schemaDSN, inv.directory, nil
	}
	if err := config.RequireExpanded("schema_from", database.SchemaFrom); err != nil {
		return "", "", usageError("database %q: %w", database.Name, err)
	}
	return database.SchemaFrom, loaded.directory(), nil
}

// sessionInput prepares the SQL inputs and Go package settings for generation.
//
// Takes loaded (*project) which holds the configuration file's location.
// Takes database (*config.Database) which holds the directories.
// Takes includeExternal (bool) which enables the configured external schema source.
//
// Returns seagull.Input which locates the SQL sources and names the output package.
// Returns error when a query or enabled external schema path cannot be inspected.
func (inv *invocation) sessionInput(loaded *project, database *config.Database, includeExternal bool) (seagull.Input, error) {
	input, err := inv.analysisInput(loaded, database, includeExternal)
	if err != nil {
		return seagull.Input{}, err
	}
	return seagull.Input{AnalysisInput: input, Package: database.Go.Package, PackagePath: packageImportPath(database.Go.Out)}, nil
}

// analysisInput locates the SQL files for analysis.
//
// Takes loaded (*project) which locates the configuration.
// Takes database (*config.Database) which names the source directories.
// Takes includeExternal (bool) which enables the configured external schema source.
//
// Returns seagull.AnalysisInput which names migrations, queries and external schemas.
// Returns error when a query or enabled external schema path cannot be inspected.
func (inv *invocation) analysisInput(loaded *project, database *config.Database, includeExternal bool) (seagull.AnalysisInput, error) {
	queries, err := inv.queryFiles(loaded, database)
	if err != nil {
		return seagull.AnalysisInput{}, err
	}
	var externalFilesystem fs.FS
	externalDirectory := ""
	if includeExternal && database.ExternalSchemas != "" {
		if _, statErr := os.Stat(database.ExternalSchemas); statErr != nil {
			return seagull.AnalysisInput{}, usageError("database %q: external_schemas %s in %s: %w",
				database.Name, inv.display(database.ExternalSchemas), inv.display(loaded.path), statErr)
		}
		root, name := schemaFileLocation(database.ExternalSchemas)
		externalFilesystem = os.DirFS(root)
		externalDirectory = name
	}
	return seagull.AnalysisInput{
		Migrations:        os.DirFS(database.Migrations),
		Queries:           queries,
		ExternalSchemas:   externalFilesystem,
		MigrationDir:      "",
		QueryDir:          "",
		ExternalSchemaDir: externalDirectory,
	}, nil
}

// queryFiles opens a database's query directory.
//
// A configuration that leaves queries out names the default directory, db/queries next to
// the configuration file. When that does not exist the database has no queries, so a
// project can generate its models alone. A query directory the configuration names that
// does not exist is an error naming it.
//
// Takes loaded (*project) which holds the configuration file's location.
// Takes database (*config.Database) which holds the query directory.
//
// Returns fs.FS which holds the query files, empty when there are none.
// Returns error which is a usage error when a named query directory does not exist.
func (inv *invocation) queryFiles(loaded *project, database *config.Database) (fs.FS, error) {
	_, err := os.Stat(database.Queries)
	if !errors.Is(err, fs.ErrNotExist) {
		return os.DirFS(database.Queries), nil
	}
	if database.Queries == filepath.Join(loaded.directory(), config.DefaultQueriesDirectory) {
		return fstest.MapFS{}, nil
	}
	return nil, usageError("database %q: the query directory %s does not exist; create it, or correct queries in %s",
		database.Name, inv.display(database.Queries), inv.display(loaded.path))
}

// requireMigrationDirectory checks that a database's migration directory exists, so a
// command that reads the migrations names the directory and the configuration file
// instead of failing to read a directory that is not there.
//
// Takes loaded (*project) which holds the configuration file's location.
// Takes database (*config.Database) which holds the migration directory.
//
// Returns error which is a usage error when the directory does not exist.
func (inv *invocation) requireMigrationDirectory(loaded *project, database *config.Database) error {
	if _, err := os.Stat(database.Migrations); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	remedy := "correct migrations in " + inv.display(loaded.path)
	if database.Migrations == filepath.Join(loaded.directory(), config.DefaultMigrationsDirectory) {
		remedy = "set migrations in " + inv.display(loaded.path) + " to the directory that holds them"
	}
	return usageError("database %q: the migration directory %s does not exist; create it, or %s",
		database.Name, inv.display(database.Migrations), remedy)
}

// schemaSource connects to a live database and returns the source that introspects it.
//
// A generator built with it leaves out the tables Seagull's migration and seed runtime
// keeps, by the names the database's migrate section gives them (see WithRuntimeTables),
// and types each view from its definition, as replaying the migrations does.
//
// Takes database (*config.Database) which names the dialect.
// Takes built (dialect.Dialect) which normalises the database's type names.
// Takes family (string) which identifies the introspection provider.
// Takes dsn (string) which is the connection string.
//
// Returns seagull.SchemaSourcePort which builds the catalogue from the database.
// Returns *sql.DB which the caller closes.
// Returns error when the dialect has no introspection or the database cannot be reached.
func (inv *invocation) schemaSource(ctx context.Context, database *config.Database, built dialect.Dialect, family, dsn string) (seagull.SchemaSourcePort, *sql.DB, error) {
	if !hasIntrospection(family) {
		return nil, nil, usageError("database %q: dialect %s cannot be introspected; use migrations or schema_path to build the schema", database.Name, database.Dialect)
	}
	connection, err := inv.openDatabase(ctx, database, family, dsn)
	if err != nil {
		return nil, nil, err
	}
	return introspector(connection, built, family), connection, nil
}

// driverFor returns the database/sql driver this binary opens for a database. It is the
// one registered with WithDriver for the dialect's name, or else for its family.
//
// Takes database (*config.Database) which names the dialect.
// Takes family (string) which is the dialect's Facts.Family.
//
// Returns string which is the driver name.
// Returns error which is a usage error when the binary has no driver for the dialect.
func (inv *invocation) driverFor(database *config.Database, family string) (string, error) {
	if name, found := inv.settings.drivers[database.Dialect]; found {
		return name, nil
	}
	if name, found := inv.settings.drivers[family]; found {
		return name, nil
	}
	if family == dialect_engine_duckdb.Family {
		return "", usageError("%s", "this "+inv.program+" has no DuckDB driver; the stock binary leaves it out because DuckDB needs cgo. "+
			"It can still generate code for DuckDB. To connect, build a custom "+inv.program+" that imports a DuckDB driver "+
			"and passes cli.WithDriver(\"duckdb\", \"duckdb\") (see the custom binaries section of docs/reference/cli.md)")
	}
	return "", usageError("this %[1]s has no database driver for dialect %[2]s; build a custom %[1]s with cli.WithDriver", inv.program, database.Dialect)
}

// openDatabase opens and pings a database. The connection string is registered with the
// error stream's redactor first, so nothing printed afterwards can carry its secrets.
//
// Takes database (*config.Database) which names the dialect.
// Takes family (string) which identifies the dialect family.
// Takes dsn (string) which is the connection string.
//
// Returns *sql.DB which the caller closes.
// Returns error which is a usage error when there is no driver, or a database error, with
// the connection string redacted, when the database cannot be reached.
func (inv *invocation) openDatabase(ctx context.Context, database *config.Database, family, dsn string) (*sql.DB, error) {
	inv.redactor.Add(dsn)
	driverName, err := inv.driverFor(database, family)
	if err != nil {
		return nil, err
	}
	connection, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, databaseError(fmt.Errorf("opening %s: %s", redact.DSN(dsn), redact.Text(err.Error(), dsn)))
	}
	if err := connection.PingContext(ctx); err != nil {
		_ = connection.Close()
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		return nil, databaseError(fmt.Errorf("connecting to %s: %s", redact.DSN(dsn), redact.Text(err.Error(), dsn)))
	}
	return connection, nil
}

// assembledDatabase reuses a validated generator or validates a manually built project.
//
// Takes loaded (*project) which holds the project and any validated settings.
// Takes database (*config.Database) which identifies the database to assemble.
//
// Returns assembledDatabase which holds the selected dialect, metadata and generator.
// Returns error when the settings cannot be assembled.
func (inv *invocation) assembledDatabase(loaded *project, database *config.Database) (assembledDatabase, error) {
	if assembled, found := loaded.assembled[database]; found {
		return assembled, nil
	}
	return inv.checkDatabase(loaded.config, database)
}

// packageImportPath finds the import path of the package generated into a directory,
// which is the module path of the nearest go.mod at or above it, followed by the
// directory's path within the module. Only the first maxGoModPrefixBytes bytes of a
// go.mod are read, which hold its module directive.
//
// Takes directory (string) which is the output directory.
//
// Returns string which is the import path, or empty when no go.mod declares a module
// above the directory.
func packageImportPath(directory string) string {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return ""
	}
	for current := absolute; ; current = filepath.Dir(current) {
		if content, found := goModPrefix(current); found {
			return moduleImportPath(declaredModule(content), current, absolute)
		}
		if filepath.Dir(current) == current {
			return ""
		}
	}
}

// goModPrefix reads the start of the go.mod in a directory, through a read-only sandbox
// rooted at the directory.
//
// Takes directory (string) which may hold a go.mod.
//
// Returns []byte which holds at most maxGoModPrefixBytes bytes of the file.
// Returns bool which is false when the directory holds no readable regular go.mod.
func goModPrefix(directory string) ([]byte, bool) {
	sandbox, err := safedisk.NewSandbox(directory, safedisk.ModeReadOnly)
	if err != nil {
		return nil, false
	}
	defer func() { _ = sandbox.Close() }()
	if info, statErr := sandbox.Stat(goModFile); statErr != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	content, err := readPrefix(sandbox, goModFile, maxGoModPrefixBytes)
	return content, err == nil
}

// moduleImportPath joins a module path and a directory's path within the module.
//
// Takes module (string) which is the module path, or empty.
// Takes root (string) which is the module's directory.
// Takes directory (string) which is a directory at or below root.
//
// Returns string which is the directory's import path, or empty when module is.
func moduleImportPath(module, root, directory string) string {
	relative, err := filepath.Rel(root, directory)
	if module == "" || err != nil {
		return ""
	}
	if relative == "." {
		return module
	}
	return module + "/" + filepath.ToSlash(relative)
}

// declaredModule reads the module path a go.mod declares.
//
// Takes content ([]byte) which is the go.mod file.
//
// Returns string which is the module path, or empty when the file declares none.
func declaredModule(content []byte) string {
	for line := range strings.Lines(string(content)) {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 || fields[0] != "module" {
			continue
		}
		if unquoted, err := strconv.Unquote(fields[1]); err == nil {
			return unquoted
		}
		return fields[1]
	}
	return ""
}

// introspector returns the source that introspects an open database of a dialect whose
// family hasIntrospection accepts.
//
// Takes connection (*sql.DB) which is the open database, and the caller keeps it.
// Takes built (dialect.Dialect) which normalises the database's type names.
// Takes family (string) which identifies the introspection provider.
//
// Returns seagull.SchemaSourcePort which builds the catalogue from the database.
func introspector(connection *sql.DB, built dialect.Dialect, family string) seagull.SchemaSourcePort {
	if family == dialect_engine_sqlite.Family {
		return schema_source_sqlite.New(connection, built)
	}
	return schema_source_postgres.New(connection, built)
}

// hasIntrospection reports whether a dialect family can be introspected. DuckDB has no
// introspection provider, so its schema comes from SQL files.
//
// Takes family (string) which is the dialect family.
//
// Returns bool which is true for the PostgreSQL and SQLite families.
func hasIntrospection(family string) bool {
	return family == dialect_engine_postgres.Family || family == dialect_engine_sqlite.Family
}
