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

// Package pgtype stands in for github.com/jackc/pgx/v5/pgtype in the runtime lane of
// emittest. It declares only the values the generated Null type's pgx scanner methods
// take.
package pgtype

import (
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// InfinityModifier marks a time or date as finite or infinite.
type InfinityModifier int8

// uuidLength is the number of bytes in a UUID.
const uuidLength = 16

// Finite marks a finite time or date.
const Finite InfinityModifier = 0

// Text is a text value, or NULL.
type Text struct {
	// String is the text.
	String string

	// Valid is false for NULL.
	Valid bool
}

// Int2 is a small integer, or NULL.
type Int2 struct {
	// Int16 holds the signed integer.
	Int16 int16

	// Valid reports whether the integer is non-NULL.
	Valid bool
}

// Int4 is an integer, or NULL.
type Int4 struct {
	// Int32 holds the signed integer.
	Int32 int32

	// Valid reports whether the integer is non-NULL.
	Valid bool
}

// Int8 is an integer, or NULL.
type Int8 struct {
	// Int64 is the integer.
	Int64 int64

	// Valid is false for NULL.
	Valid bool
}

// Float8 is a float, or NULL.
type Float8 struct {
	// Float64 is the float.
	Float64 float64

	// Valid is false for NULL.
	Valid bool
}

// Bool is a boolean, or NULL.
type Bool struct {
	// Bool is the boolean.
	Bool bool

	// Valid is false for NULL.
	Valid bool
}

// Timestamptz is a time with a time zone, or NULL.
type Timestamptz struct {
	// Time is the time.
	Time time.Time

	// InfinityModifier marks an infinite time.
	InfinityModifier InfinityModifier

	// Valid is false for NULL.
	Valid bool
}

// Value returns the time.
//
// Returns driver.Value which is the time, or nil for NULL.
// Returns error which is always nil.
func (value Timestamptz) Value() (driver.Value, error) {
	if !value.Valid {
		return nil, nil
	}
	return value.Time, nil
}

// Timestamp is a time without a time zone, or NULL.
type Timestamp struct {
	// Time is the time.
	Time time.Time

	// InfinityModifier marks an infinite time.
	InfinityModifier InfinityModifier

	// Valid is false for NULL.
	Valid bool
}

// Value returns the time.
//
// Returns driver.Value which is the time, or nil for NULL.
// Returns error which is always nil.
func (value Timestamp) Value() (driver.Value, error) {
	if !value.Valid {
		return nil, nil
	}
	return value.Time, nil
}

// Date is a date, or NULL.
type Date struct {
	// Time is the date.
	Time time.Time

	// InfinityModifier marks an infinite date.
	InfinityModifier InfinityModifier

	// Valid is false for NULL.
	Valid bool
}

// Value returns the date.
//
// Returns driver.Value which is the date, or nil for NULL.
// Returns error which is always nil.
func (value Date) Value() (driver.Value, error) {
	if !value.Valid {
		return nil, nil
	}
	return value.Time, nil
}

// Scan reads a time with a zone from its text, as PostgreSQL writes it.
//
// Takes source (any) which is the text.
//
// Returns error when source is not such a time.
func (value *Timestamptz) Scan(source any) error {
	moment, err := parseStandInTime(source, "2006-01-02 15:04:05.999999999Z07")
	*value = Timestamptz{Time: moment, InfinityModifier: Finite, Valid: err == nil}
	return err
}

// Scan reads a time without a zone from its text, as PostgreSQL writes it.
//
// Takes source (any) which is the text.
//
// Returns error when source is not such a time.
func (value *Timestamp) Scan(source any) error {
	moment, err := parseStandInTime(source, "2006-01-02 15:04:05.999999999")
	*value = Timestamp{Time: moment, InfinityModifier: Finite, Valid: err == nil}
	return err
}

// Scan reads a date from its text, as PostgreSQL writes it.
//
// Takes source (any) which is the text.
//
// Returns error when source is not a date.
func (value *Date) Scan(source any) error {
	moment, err := parseStandInTime(source, "2006-01-02")
	*value = Date{Time: moment, InfinityModifier: Finite, Valid: err == nil}
	return err
}

// parseStandInTime parses a time's text in one layout.
//
// Takes source (any) which must be text.
// Takes layout (string) which is the layout the text must match.
//
// Returns time.Time which is the time.
// Returns error when source is not text in that layout.
func parseStandInTime(source any, layout string) (time.Time, error) {
	text, ok := source.(string)
	if !ok {
		return time.Time{}, fmt.Errorf("pgtype stand-in: cannot scan %T into a time", source)
	}
	return time.Parse(layout, text)
}

// UUID is a UUID, or NULL.
type UUID struct {
	// Bytes is the UUID.
	Bytes [uuidLength]byte

	// Valid is false for NULL.
	Valid bool
}

// Value returns the UUID's bytes.
//
// Returns driver.Value which is the bytes, or nil for NULL.
// Returns error which is always nil.
func (value UUID) Value() (driver.Value, error) {
	if !value.Valid {
		return nil, nil
	}
	return value.Bytes[:], nil
}

// Scan reads a UUID from its sixteen bytes or its text.
//
// Takes source (any) which is the bytes, the text, or nil for NULL.
//
// Returns error when source is not a UUID.
func (value *UUID) Scan(source any) error {
	switch typed := source.(type) {
	case nil:
		clear(value.Bytes[:])
		value.Valid = false
		return nil
	case []byte:
		if len(typed) == len(value.Bytes) {
			*value = UUID{Bytes: [uuidLength]byte(typed), Valid: true}
			return nil
		}
		return value.Scan(string(typed))
	case string:
		decoded, err := hex.DecodeString(strings.ReplaceAll(typed, "-", ""))
		if err != nil || len(decoded) != len(value.Bytes) {
			return fmt.Errorf("pgtype stand-in: cannot scan %q into a UUID", typed)
		}
		*value = UUID{Bytes: [uuidLength]byte(decoded), Valid: true}
		return nil
	default:
		return fmt.Errorf("pgtype stand-in: cannot scan %T into a UUID", source)
	}
}

// Numeric is a number, or NULL, held here as its text.
type Numeric struct {
	// Text is the number's text.
	Text string

	// Valid is false for NULL.
	Valid bool
}

// Value returns the number's text.
//
// Returns driver.Value which is the text, or nil for NULL.
// Returns error which is always nil.
func (value Numeric) Value() (driver.Value, error) {
	if !value.Valid {
		return nil, nil
	}
	return value.Text, nil
}

// Interval is an interval, or NULL.
type Interval struct {
	// Microseconds is the interval's time part.
	Microseconds int64

	// Days is the interval's days.
	Days int32

	// Months is the interval's months.
	Months int32

	// Valid is false for NULL.
	Valid bool
}

// Value returns the interval's microseconds.
//
// Returns driver.Value which is the microseconds, or nil for NULL.
// Returns error which is always nil.
func (value Interval) Value() (driver.Value, error) {
	if !value.Valid {
		return nil, nil
	}
	return value.Microseconds, nil
}

// Scan reads an interval from its microseconds.
//
// Takes source (any) which is the microseconds, or nil for NULL.
//
// Returns error when source is neither nil nor an int64.
func (value *Interval) Scan(source any) error {
	if source == nil {
		*value = Interval{Microseconds: 0, Days: 0, Months: 0, Valid: false}
		return nil
	}
	microseconds, ok := source.(int64)
	if !ok {
		return fmt.Errorf("pgtype stand-in: cannot scan %T into an Interval", source)
	}
	*value = Interval{Microseconds: microseconds, Days: 0, Months: 0, Valid: true}
	return nil
}
