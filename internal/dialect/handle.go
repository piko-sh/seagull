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

package dialect

import (
	"context"

	"seagull.sh/seagull/internal/logging"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// operationHandleInfo names the held dialect's Info call in a recovered panic.
	operationHandleInfo = "dialect Info"

	// operationHandleNormalise names the held dialect's NormaliseTypeName call in a
	// recovered panic.
	operationHandleNormalise = "dialect NormaliseTypeName"
)

// Dialect is a SQL dialect as the generator and the tools around it hold one, made of the
// facts generated code reads about it and how it names its types.
//
// A built-in engine's New and the registry's New make one. The zero Dialect holds no
// dialect. The generator refuses it, its Info is the zero Facts, and every type it names
// is of the unknown category.
//
// Dialect implements TypeNormaliserPort for use with live schema sources.
type Dialect struct {
	// port is the dialect behind the handle, or nil for the zero Dialect.
	port DialectPort
}

var _ TypeNormaliserPort = Dialect{}

// Info copies the facts generated code and tools use about the dialect.
//
// Info recovers and logs a panic from the dialect once, with its stack.
//
// Returns Facts which belong to the caller, or zero facts if the handle is empty or the
// dialect panics.
func (handle Dialect) Info() (facts Facts) {
	if handle.port == nil {
		return Facts{}
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			logging.LogRecoveredPanic(context.Background(), operationHandleInfo, recovered)
			facts = Facts{}
		}
	}()
	info := handle.port.Info()
	return info.Facts.Clone()
}

// NormaliseTypeName resolves a type name and its modifiers using the held dialect.
//
// NormaliseTypeName recovers and logs a panic from the dialect once, with its stack.
//
// Takes name (string) which is the dialect's type name.
// Takes modifiers (...int) which are type parameters such as precision, scale or length.
//
// Returns sqlmodel.SQLType which has the unknown category and keeps name if the handle is
// empty or the dialect panics.
func (handle Dialect) NormaliseTypeName(name string, modifiers ...int) (normalised sqlmodel.SQLType) {
	if handle.port == nil {
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, name)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			logging.LogRecoveredPanic(context.Background(), operationHandleNormalise, recovered)
			normalised = sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, name)
		}
	}()
	return handle.port.NormaliseTypeName(name, modifiers...)
}

// Wrap returns the Dialect that holds a dialect.
//
// Takes port (DialectPort) which is the dialect, or nil for the zero Dialect.
//
// Returns Dialect which holds it.
func Wrap(port DialectPort) Dialect {
	return Dialect{port: port}
}

// Unwrap returns the dialect a Dialect holds.
//
// Takes handle (Dialect) which holds the dialect.
//
// Returns DialectPort which is the dialect, or nil for the zero Dialect.
func Unwrap(handle Dialect) DialectPort {
	return handle.port
}
