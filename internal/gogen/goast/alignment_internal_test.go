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

package goast

import (
	"database/sql"
	"encoding/json"
	"net/netip"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPackageLayoutsMatchTheTypesTheyDescribe(t *testing.T) {
	t.Parallel()

	if strconv.IntSize != wordSize*8 {
		t.Skip("the layouts are those of a 64-bit platform")
	}
	testCases := []struct {
		described reflect.Type
		name      string
	}{
		{name: "time.Time", described: reflect.TypeFor[time.Time]()},
		{name: "time.Duration", described: reflect.TypeFor[time.Duration]()},
		{name: "json.RawMessage", described: reflect.TypeFor[json.RawMessage]()},
		{name: "sql.RawBytes", described: reflect.TypeFor[sql.RawBytes]()},
		{name: "netip.Addr", described: reflect.TypeFor[netip.Addr]()},
		{name: "netip.Prefix", described: reflect.TypeFor[netip.Prefix]()},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			layout := packageLayout(testCase.name)
			require.Equal(t, testCase.described.Align(), layout.align)
			require.EqualValues(t, testCase.described.Size(), layout.size)
		})
	}
}
