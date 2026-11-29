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

package dialectkit

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// specFlagNullOnNull marks a signature whose result is NULL when any argument is NULL.
	specFlagNullOnNull = "null-on-null"

	// specFlagNeverNull marks a signature that never returns NULL.
	specFlagNeverNull = "never-null"

	// specFlagCalledOnNull marks a signature that is called even with NULL arguments.
	specFlagCalledOnNull = "called-on-null"

	// specFlagNoValues marks an aggregate that returns NULL on an empty or all-NULL input.
	specFlagNoValues = "null-without-values"

	// specFlagNoFiniteValues marks an aggregate that can also return NULL on infinities.
	specFlagNoFiniteValues = "null-without-finite-values"

	// specFlagEmptyTextNulls names the zero-based argument whose empty string makes the
	// result NULL.
	specFlagEmptyTextNulls = "empty-text-nulls"

	// specFlagZeroNulls names the zero-based argument whose zero makes the result NULL.
	specFlagZeroNulls = "zero-nulls"

	// specFlagNonNumericNulls names the zero-based argument whose text that is no number
	// makes the result NULL.
	specFlagNonNumericNulls = "non-numeric-nulls"

	// specFlagNullingArgument names the zero-based argument whose NULL alone makes the
	// result NULL.
	specFlagNullingArgument = "nulling-argument"

	// specFlagAggregate marks an aggregate.
	specFlagAggregate = "aggregate"

	// specFlagWindow marks a window function the engine takes only with an OVER clause.
	specFlagWindow = "window"

	// specFlagVariadic marks a signature whose last argument repeats and gives its minimum
	// argument count.
	specFlagVariadic = "variadic"

	// specFlagMinArguments gives the minimum argument count of a signature whose trailing
	// arguments are optional.
	specFlagMinArguments = "min-arguments"

	// specFlagReturnsSet marks a set-returning signature.
	specFlagReturnsSet = "returns-set"

	// specFlagReturnTypeFrom names the one-based argument whose type the result takes.
	specFlagReturnTypeFrom = "return-type-from"

	// specFlagModifiesData marks a signature that may modify data.
	specFlagModifiesData = "modifies-data"

	// specFlagSchema names the schema the signature belongs to.
	specFlagSchema = "schema"

	// specFlagAddedIn names the server release that added the signature.
	specFlagAddedIn = "added-in"

	// specFlagRemovedIn names the server release that removed the signature.
	specFlagRemovedIn = "removed-in"

	// specMarkerOptional ends an argument that has a default and may be left out.
	specMarkerOptional = '?'

	// specMarkerNotNull ends an argument that must not be NULL.
	specMarkerNotNull = '!'
)

// FunctionSpec stores the parsed signatures in a built-in function catalogue.
//
// The text holds one signature per line, in registration order. Blank lines and lines
// starting with # are ignored. A signature line reads
//
//	name(argument, ...) return-type flag ...
//
// where each argument is a type spelling, optionally preceded by the argument's name, and
// optionally followed by ? when it has a default and may be left out and ! when it must
// not be NULL, as in round(x decimal, places integer?) decimal. Commas, spaces, ? and !
// inside parentheses, square brackets or single quotes belong to the type spelling, so a
// spelling such as map(text, integer) or decimal(18, 3) needs no quoting. A spelling must
// not hold a space outside them.
//
// null-on-null, never-null and called-on-null override the default NULL behaviour.
// nulling-argument=N makes a NULL in argument N the only nulling input.
// empty-text-nulls=N, zero-nulls=N and non-numeric-nulls=N also yield NULL for empty
// text, zero or nonnumeric text in argument N. These flags use zero-based indexes.
//
// aggregate and window mark aggregates and window functions. Window functions require
// OVER. null-without-values and null-without-finite-values describe when an aggregate
// returns NULL. variadic=N repeats the final argument and sets the minimum arity.
// min-arguments=N sets the minimum arity without repeating an argument.
//
// returns-set marks a set-returning function. return-type-from=N uses the type of the
// one-based argument N. modifies-data marks functions that can write data. schema=NAME
// sets the function schema. added-in=VERSION includes the first supported release.
// removed-in=VERSION excludes that release and later ones.
type FunctionSpec struct {
	// spellings holds each distinct type spelling once, in order of first use, and a
	// signature names its types by index into it.
	spellings []string

	// signatures holds the decoded signatures in line order.
	signatures []specSignature
}

// Register adds every signature in the spec through hooks.Add, in line order, whatever
// release added or removed it.
//
// Each registration creates fresh signatures and argument slices. Their SQL types come
// from hooks.ResolveType, which controls any sharing within those types. A nil spec
// registers nothing.
//
// Takes hooks (FunctionSpecHooks) which resolve the type spellings, give the default NULL
// behaviour and file each signature.
func (s *FunctionSpec) Register(hooks FunctionSpecHooks) {
	s.RegisterFor(dialect.ServerVersion{}, hooks)
}

// RegisterFor adds the signatures a server release has through hooks.Add, in line order,
// as Register does. A signature added in a later release, or removed in this release or
// an earlier one, is left out.
//
// Takes release (dialect.ServerVersion) which is the server release, or the zero version
// to add every signature.
// Takes hooks (FunctionSpecHooks) which resolve the type spellings, give the default NULL
// behaviour and file each signature.
func (s *FunctionSpec) RegisterFor(release dialect.ServerVersion, hooks FunctionSpecHooks) {
	if s == nil {
		return
	}
	types := make([]sqlmodel.SQLType, len(s.spellings))
	for index, spelling := range s.spellings {
		types[index] = hooks.ResolveType(spelling)
	}
	for index := range s.signatures {
		entry := &s.signatures[index]
		if !entry.availableIn(release) {
			continue
		}
		registered := hooks.Add(entry.name, entry.function(types, hooks.DefaultNullability))
		if registered == nil {
			continue
		}
		if entry.modifiesData {
			registered.DataAccess = sqlmodel.DataAccessModifiesData
		}
		if entry.schema != "" {
			registered.Schema = entry.schema
		}
	}
}

// spellingIndex returns the index of a type spelling, adding it on first use.
//
// Takes indexes (map[string]int) which maps each spelling seen so far to its index.
// Takes spelling (string) which is the type spelling.
//
// Returns int which is the spelling's index into the spec's spellings.
func (s *FunctionSpec) spellingIndex(indexes map[string]int, spelling string) int {
	if index, found := indexes[spelling]; found {
		return index
	}
	index := len(s.spellings)
	s.spellings = append(s.spellings, spelling)
	indexes[spelling] = index
	return index
}

// FunctionSpecHooks supplies the dialect's own facts when a FunctionSpec is registered.
type FunctionSpecHooks struct {
	// ResolveType returns the type a spelling in the spec names, resolved by the dialect's
	// own type table or normaliser. Each distinct spelling is resolved once per Register
	// call.
	ResolveType func(spelling string) sqlmodel.SQLType

	// DefaultNullability returns the NULL behaviour of a signature whose line names none,
	// given its name and whether it is an aggregate. When nil, such a signature keeps the
	// zero FunctionNullableBehaviour.
	DefaultNullability func(name string, aggregate bool) sqlmodel.FunctionNullableBehaviour

	// Add files a signature under its name and returns the registered signature, such as
	// CatalogueBuilder.Add.
	Add func(name string, signature *sqlmodel.Function) *sqlmodel.Function
}

// specSignature is one decoded signature line.
type specSignature struct {
	// name is the function name.
	name string

	// schema is the schema the signature belongs to, or empty.
	schema string

	// arguments holds the arguments in order.
	arguments []specArgument

	// addedIn is the server release that added the signature, or zero.
	addedIn dialect.ServerVersion

	// removedIn is the server release that removed the signature, or zero.
	removedIn dialect.ServerVersion

	// returnType is the index of the result type's spelling.
	returnType int

	// emptyTextNulls is the one-based argument empty-text-nulls or zero-nulls names, or
	// zero. Both flags share it, as both leave a call with a literal there non-null.
	emptyTextNulls int

	// nonNumericNulls is the one-based argument non-numeric-nulls names, or zero.
	nonNumericNulls int

	// nullingArgument is the zero-based argument whose NULL alone makes the result NULL,
	// read when nullability is FunctionNullableNullWhenArgumentNull.
	nullingArgument int

	// minArguments is the minimum argument count, or zero.
	minArguments int

	// returnTypeFromArgument is the one-based argument whose type the result takes, or zero.
	returnTypeFromArgument int

	// nullability is the NULL behaviour the line names, read when hasNullability is set.
	nullability sqlmodel.FunctionNullableBehaviour

	// hasNullability reports whether the line names the NULL behaviour.
	hasNullability bool

	// aggregate reports an aggregate.
	aggregate bool

	// window reports a window function taken only with an OVER clause.
	window bool

	// variadic reports a signature whose last argument repeats.
	variadic bool

	// returnsSet reports a set-returning signature.
	returnsSet bool

	// modifiesData reports a signature that may modify data.
	modifiesData bool
}

// availableIn reports whether a server release has the signature.
//
// Takes release (dialect.ServerVersion) which is the release, or the zero version for any
// release.
//
// Returns bool which is false when the release is older than the one that added the
// signature, or the one that removed it or newer.
func (s *specSignature) availableIn(release dialect.ServerVersion) bool {
	if release.IsZero() {
		return true
	}
	if !s.addedIn.IsZero() && release.Compare(s.addedIn) < 0 {
		return false
	}
	return s.removedIn.IsZero() || release.Compare(s.removedIn) < 0
}

// function builds the signature a line describes.
//
// Takes types ([]sqlmodel.SQLType) which holds the resolved type of each spelling, by
// index.
// Takes defaultNullability (func(string, bool) sqlmodel.FunctionNullableBehaviour) which
// gives the NULL behaviour when the line names none, or is nil.
//
// Returns *sqlmodel.Function which is the signature, not yet registered.
func (s *specSignature) function(
	types []sqlmodel.SQLType,
	defaultNullability func(string, bool) sqlmodel.FunctionNullableBehaviour,
) *sqlmodel.Function {
	function := &sqlmodel.Function{}
	function.Name = s.name
	function.ReturnType = types[s.returnType]
	if len(s.arguments) > 0 {
		function.Arguments = make([]sqlmodel.FunctionArgument, len(s.arguments))
		for index := range s.arguments {
			argument := &s.arguments[index]
			function.Arguments[index] = sqlmodel.FunctionArgument{
				Name:       argument.name,
				Type:       types[argument.typeIndex],
				IsOptional: argument.optional,
				NotNull:    argument.notNull,
			}
		}
	}
	switch {
	case s.hasNullability:
		function.NullableBehaviour = s.nullability
		function.NullingArgument = s.nullingArgument
	case defaultNullability != nil:
		function.NullableBehaviour = defaultNullability(s.name, s.aggregate)
	}
	function.IsAggregate = s.aggregate
	function.IsWindowOnly = s.window
	function.IsVariadic = s.variadic
	function.MinArguments = s.minArguments
	function.ReturnsSet = s.returnsSet
	function.ReturnTypeFromArgument = s.returnTypeFromArgument
	function.NullUnlessLiteral = s.emptyTextNulls
	function.NullOnNonNumeric = s.nonNumericNulls
	return function
}

// applyFlag records one flag on the signature.
//
// Takes flag (string) which is the flag, with its =value when it takes one.
//
// Returns error when the flag is unknown, repeats a NULL behaviour, or has a malformed
// value.
func (s *specSignature) applyFlag(flag string) error {
	key, value, hasValue := strings.Cut(flag, "=")
	switch key {
	case specFlagNullOnNull, specFlagNeverNull, specFlagCalledOnNull, specFlagNoValues, specFlagNoFiniteValues:
		return s.setNullability(flag, specNullability(key), hasValue)
	case specFlagEmptyTextNulls, specFlagZeroNulls:
		position, err := specArgumentPosition(flag, value, hasValue)
		s.emptyTextNulls = position
		return err
	case specFlagNonNumericNulls:
		position, err := specArgumentPosition(flag, value, hasValue)
		s.nonNumericNulls = position
		return err
	case specFlagNullingArgument:
		position, err := specCount(flag, value, hasValue)
		if err != nil {
			return err
		}
		s.nullingArgument = position
		return s.setNullability(flag, sqlmodel.FunctionNullableNullWhenArgumentNull, false)
	case specFlagVariadic:
		minimum, err := specCount(flag, value, hasValue)
		s.variadic = true
		s.minArguments = minimum
		return err
	case specFlagMinArguments:
		minimum, err := specCount(flag, value, hasValue)
		s.minArguments = minimum
		return err
	case specFlagReturnTypeFrom:
		position, err := specCount(flag, value, hasValue)
		s.returnTypeFromArgument = position
		return err
	case specFlagSchema:
		if !hasValue || value == "" {
			return fmt.Errorf("flag %q needs a schema name", flag)
		}
		s.schema = value
		return nil
	case specFlagAddedIn:
		return specRelease(flag, value, hasValue, &s.addedIn)
	case specFlagRemovedIn:
		return specRelease(flag, value, hasValue, &s.removedIn)
	}
	return s.applySwitch(flag, hasValue)
}

// applySwitch records a flag that takes no value.
//
// Takes flag (string) which is the flag.
// Takes hasValue (bool) which is true when the flag was given a value.
//
// Returns error when the flag is unknown or was given a value.
func (s *specSignature) applySwitch(flag string, hasValue bool) error {
	switch {
	case hasValue:
		return fmt.Errorf("unknown flag %q", flag)
	case flag == specFlagAggregate:
		s.aggregate = true
	case flag == specFlagWindow:
		s.window = true
	case flag == specFlagReturnsSet:
		s.returnsSet = true
	case flag == specFlagModifiesData:
		s.modifiesData = true
	default:
		return fmt.Errorf("unknown flag %q", flag)
	}
	return nil
}

// setNullability records the line's NULL behaviour, once.
//
// Takes flag (string) which is the flag naming it, for the error.
// Takes nullability (sqlmodel.FunctionNullableBehaviour) which is the behaviour.
// Takes hasValue (bool) which is true when the flag was wrongly given a value.
//
// Returns error when the line already named a NULL behaviour or the flag has a value.
func (s *specSignature) setNullability(flag string, nullability sqlmodel.FunctionNullableBehaviour, hasValue bool) error {
	if hasValue {
		return fmt.Errorf("flag %q takes no value", flag)
	}
	if s.hasNullability {
		return fmt.Errorf("flag %q repeats the NULL behaviour", flag)
	}
	s.nullability = nullability
	s.hasNullability = true
	return nil
}

// validate checks that the positions the flags name fall within the argument list, and
// that a signature is added before it is removed.
//
// Returns error when nulling-argument, return-type-from, empty-text-nulls, zero-nulls or
// non-numeric-nulls names a missing argument, or removed-in is not after added-in.
func (s *specSignature) validate() error {
	if !s.addedIn.IsZero() && !s.removedIn.IsZero() && s.removedIn.Compare(s.addedIn) <= 0 {
		return fmt.Errorf("%s=%s is not after %s=%s", specFlagRemovedIn, s.removedIn, specFlagAddedIn, s.addedIn)
	}
	if s.nullability == sqlmodel.FunctionNullableNullWhenArgumentNull && s.nullingArgument >= len(s.arguments) {
		return fmt.Errorf("nulling-argument=%d names no argument", s.nullingArgument)
	}
	if s.returnTypeFromArgument > len(s.arguments) {
		return fmt.Errorf("return-type-from=%d names no argument", s.returnTypeFromArgument)
	}
	if s.emptyTextNulls > len(s.arguments) {
		return fmt.Errorf("%s=%d names no argument", specFlagEmptyTextNulls, s.emptyTextNulls-1)
	}
	if s.nonNumericNulls > len(s.arguments) {
		return fmt.Errorf("%s=%d names no argument", specFlagNonNumericNulls, s.nonNumericNulls-1)
	}
	return nil
}

// specArgument is one decoded argument.
type specArgument struct {
	// name is the argument name, or empty.
	name string

	// typeSpelling is the spelling of the argument type, read while the line is decoded.
	typeSpelling string

	// typeIndex is the index of the argument type's spelling.
	typeIndex int

	// optional reports an argument with a default that may be left out.
	optional bool

	// notNull reports an argument that must not be NULL.
	notNull bool
}

// specScanner tracks bracket depth and single quotes while a spec line is scanned.
type specScanner struct {
	// depth is the number of parentheses and square brackets open.
	depth int

	// quoted reports a position inside single quotes.
	quoted bool
}

// step advances the scanner over one byte.
//
// Takes character (byte) which is the byte scanned.
//
// Returns bool which is true when the byte closes a bracket.
func (s *specScanner) step(character byte) bool {
	switch {
	case character == '\'':
		s.quoted = !s.quoted
	case s.quoted:
	case character == '(' || character == '[':
		s.depth++
	case character == ')' || character == ']':
		s.depth--
		return true
	}
	return false
}

// ParseFunctionSpec decodes a function spec.
//
// A line that does not decode is left out of the result and reported in the error, so the
// caller always gets every signature that did decode. An embedded spec is fixed at build
// time, so a dialect's tests assert that it decodes without error.
//
// Takes source (string) which is the spec text.
//
// Returns *FunctionSpec which holds every signature that decoded, in line order.
// Returns error which joins one error per line that did not decode, or nil.
func ParseFunctionSpec(source string) (*FunctionSpec, error) {
	spec := &FunctionSpec{
		spellings:  nil,
		signatures: make([]specSignature, 0, strings.Count(source, "\n")+1),
	}
	indexes := make(map[string]int)
	var problems []error
	lineNumber := 0
	for line := range strings.Lines(source) {
		lineNumber++
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed[0] == '#' {
			continue
		}
		signature, returnType, err := parseSpecLine(trimmed)
		if err != nil {
			problems = append(problems, fmt.Errorf("function spec line %d: %w", lineNumber, err))
			continue
		}
		signature.returnType = spec.spellingIndex(indexes, returnType)
		for index := range signature.arguments {
			signature.arguments[index].typeIndex = spec.spellingIndex(indexes, signature.arguments[index].typeSpelling)
		}
		spec.signatures = append(spec.signatures, signature)
	}
	return spec, errors.Join(problems...)
}

// EmbeddedFunctionSpec returns a function that decodes a spec embedded in a dialect the
// first time it is called and gives the same result on every call after.
//
// The result holds every signature that decoded, as ParseFunctionSpec gives them, and an
// error naming each line that did not, so a dialect can register what decoded and still
// report the rest.
//
// Takes source (string) which is the spec text.
//
// Returns func() (*FunctionSpec, error) which returns the decoded spec, and an error
// wrapping the decode error when a line did not decode.
func EmbeddedFunctionSpec(source string) func() (*FunctionSpec, error) {
	return sync.OnceValues(func() (*FunctionSpec, error) {
		spec, err := ParseFunctionSpec(source)
		if err != nil {
			return spec, fmt.Errorf("decoding embedded function spec: %w", err)
		}
		return spec, nil
	})
}

// parseSpecLine decodes one signature line.
//
// Takes line (string) which is the trimmed line.
//
// Returns specSignature which is the decoded signature, its type indexes not yet set.
// Returns string which is the spelling of the result type.
// Returns error when the line is malformed.
func parseSpecLine(line string) (specSignature, string, error) {
	signature := specSignature{}
	open := strings.IndexByte(line, '(')
	if open <= 0 {
		return signature, "", errors.New("expected a function name followed by (")
	}
	signature.name = line[:open]
	if strings.ContainsAny(signature.name, " \t") {
		return signature, "", fmt.Errorf("function name %q holds a space", signature.name)
	}
	closing := closingBracket(line, open)
	if closing < 0 || !balancedBrackets(line) {
		return signature, "", errors.New("unbalanced brackets or quotes")
	}
	arguments, err := parseSpecArguments(line[open+1 : closing])
	if err != nil {
		return signature, "", err
	}
	signature.arguments = arguments
	words := topLevelFields(line[closing+1:], isSpecSpace, false)
	if len(words) == 0 {
		return signature, "", errors.New("missing return type")
	}
	for _, flag := range words[1:] {
		if err := signature.applyFlag(flag); err != nil {
			return signature, "", err
		}
	}
	err = signature.validate()
	return signature, words[0], err
}

// parseSpecArguments decodes a comma-separated argument list.
//
// Takes text (string) which is the text between the parentheses.
//
// Returns []specArgument which holds the arguments in order, or nil when there are none.
// Returns error when an argument is malformed.
func parseSpecArguments(text string) ([]specArgument, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	parts := topLevelFields(text, func(character byte) bool { return character == ',' }, true)
	arguments := make([]specArgument, 0, len(parts))
	for _, part := range parts {
		argument, err := parseSpecArgument(part)
		if err != nil {
			return nil, err
		}
		arguments = append(arguments, argument)
	}
	return arguments, nil
}

// parseSpecArgument decodes an argument name, type and optional suffix markers.
//
// Takes text (string) which is the argument text.
//
// Returns specArgument which is the decoded argument.
// Returns error when the argument is empty or holds more than a name and a type.
func parseSpecArgument(text string) (specArgument, error) {
	argument := specArgument{}
	text = strings.TrimSpace(text)
	for text != "" {
		last := text[len(text)-1]
		if last == specMarkerOptional && !argument.optional {
			argument.optional = true
		} else if last == specMarkerNotNull && !argument.notNull {
			argument.notNull = true
		} else {
			break
		}
		text = strings.TrimSpace(text[:len(text)-1])
	}
	words := topLevelFields(text, isSpecSpace, false)
	switch len(words) {
	case 1:
		argument.typeSpelling = words[0]
	case 2:
		argument.name = words[0]
		argument.typeSpelling = words[1]
	default:
		return argument, fmt.Errorf("argument %q is not a type with an optional name", text)
	}
	return argument, nil
}

// specNullability maps a NULL behaviour flag to its behaviour.
//
// Takes flag (string) which is null-on-null, never-null or called-on-null.
//
// Returns sqlmodel.FunctionNullableBehaviour which is the behaviour.
func specNullability(flag string) sqlmodel.FunctionNullableBehaviour {
	switch flag {
	case specFlagNoValues:
		return sqlmodel.FunctionNullableNoValues
	case specFlagNoFiniteValues:
		return sqlmodel.FunctionNullableNoFiniteValues
	case specFlagNullOnNull:
		return sqlmodel.FunctionNullableReturnsNullOnNull
	case specFlagNeverNull:
		return sqlmodel.FunctionNullableNeverNull
	default:
		return sqlmodel.FunctionNullableCalledOnNull
	}
}

// specCount parses a flag's non-negative whole-number value.
//
// Takes flag (string) which is the whole flag, for the error.
// Takes value (string) which is the text after =.
// Takes hasValue (bool) which is true when the flag has a value.
//
// Returns int which is the value.
// Returns error when the value is missing, not a whole number or negative.
func specCount(flag string, value string, hasValue bool) (int, error) {
	count, err := strconv.Atoi(value)
	if !hasValue || err != nil || count < 0 {
		return 0, fmt.Errorf("flag %q needs a non-negative whole number", flag)
	}
	return count, nil
}

// specRelease parses a flag's server release, once.
//
// Takes flag (string) which is the whole flag, for the error.
// Takes value (string) which is the text after =.
// Takes hasValue (bool) which is true when the flag has a value.
// Takes release (*dialect.ServerVersion) which receives the release.
//
// Returns error when the flag repeats, or its value is missing or not a version such as
// 9.0.
func specRelease(flag string, value string, hasValue bool, release *dialect.ServerVersion) error {
	if !release.IsZero() {
		return fmt.Errorf("flag %q repeats the release", flag)
	}
	parsed, err := dialect.ParseServerVersion(value)
	if !hasValue || err != nil || parsed.IsZero() {
		return fmt.Errorf("flag %q needs a release such as 9.0", flag)
	}
	*release = parsed
	return nil
}

// specArgumentPosition reads a flag's zero-based argument position and gives it
// one-based, so zero can mean the flag is absent.
//
// Takes flag (string) which is the whole flag, for the error message.
// Takes value (string) which is the text after =.
// Takes hasValue (bool) which is true when the flag was given a value.
//
// Returns int which is the one-based position, or zero on error.
// Returns error when the value is not a non-negative whole number or is too large to give
// one-based.
func specArgumentPosition(flag string, value string, hasValue bool) (int, error) {
	position, err := specCount(flag, value, hasValue)
	if err != nil {
		return 0, err
	}
	if position == math.MaxInt {
		return 0, fmt.Errorf("flag %q names an argument position that is too large", flag)
	}
	return position + 1, nil
}

// isSpecSpace reports whether a byte separates words in a spec line.
//
// Takes character (byte) which is the byte to test.
//
// Returns bool which is true for a space or a tab.
func isSpecSpace(character byte) bool {
	return character == ' ' || character == '\t'
}

// closingBracket finds the parenthesis that closes the one at open.
//
// Takes text (string) which is the text to search.
// Takes open (int) which is the offset of the opening parenthesis.
//
// Returns int which is the offset of the closing parenthesis, or -1 when it is missing.
func closingBracket(text string, open int) int {
	scanner := specScanner{}
	for index := open; index < len(text); index++ {
		if scanner.step(text[index]) && scanner.depth == 0 {
			return index
		}
	}
	return -1
}

// balancedBrackets reports whether every parenthesis and square bracket in text closes in
// order and every single quote is closed.
//
// Takes text (string) which is the text to check.
//
// Returns bool which is true when the brackets and quotes balance.
func balancedBrackets(text string) bool {
	scanner := specScanner{}
	for index := range len(text) {
		scanner.step(text[index])
		if scanner.depth < 0 {
			return false
		}
	}
	return scanner.depth == 0 && !scanner.quoted
}

// topLevelFields splits text at the separator bytes that lie outside parentheses, square
// brackets and single quotes, trimming each field.
//
// Takes text (string) which is the text to split.
// Takes separator (func(byte) bool) which reports a separating byte.
// Takes keepEmpty (bool) which keeps empty fields rather than dropping them, so a
// separator with nothing beside it shows.
//
// Returns []string which holds the fields in order.
func topLevelFields(text string, separator func(byte) bool, keepEmpty bool) []string {
	var fields []string
	scanner := specScanner{}
	start := 0
	for index := range len(text) {
		character := text[index]
		if scanner.depth == 0 && !scanner.quoted && separator(character) {
			fields = appendSpecField(fields, text[start:index], keepEmpty)
			start = index + 1
			continue
		}
		scanner.step(character)
	}
	return appendSpecField(fields, text[start:], keepEmpty)
}

// appendSpecField appends a trimmed field, unless it is empty and empty fields are
// dropped.
//
// Takes fields ([]string) which holds the fields so far.
// Takes field (string) which is the field to add.
// Takes keepEmpty (bool) which keeps an empty field.
//
// Returns []string which holds the fields with field added.
func appendSpecField(fields []string, field string, keepEmpty bool) []string {
	if trimmed := strings.TrimSpace(field); trimmed != "" || keepEmpty {
		return append(fields, trimmed)
	}
	return fields
}
