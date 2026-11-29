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

package emit_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gomodel"
)

type plainEmitter struct{}

func (plainEmitter) Emit(context.Context, *emit.Request) ([]gomodel.GeneratedFile, error) {
	return nil, nil
}

type portedEmitter struct {
	plainEmitter
	declares bool
}

func (portedEmitter) DefaultTypes(*dialect.Facts) gomodel.TypeSlots { return gomodel.TypeSlots{} }

func (portedEmitter) BindsNullElements(*dialect.Facts) bool { return true }

func (portedEmitter) Check(*emit.Request) []emit.Problem { return nil }

func (portedEmitter) PreparerFor(emit.EmitterPort) emit.PackagePreparer {
	return func(*emit.Request) emit.PreparedPackage { return emit.PreparedPackage{} }
}

func (emitter portedEmitter) DeclaresNullType() bool { return emitter.declares }

func (portedEmitter) Reserve(*dialect.Facts, *emit.Style) emit.Reservation { return emit.Reservation{} }

func TestCapabilitiesOfResolvesTheOptionalPortsOnce(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		emitter  emit.EmitterPort
		ports    bool
		declares bool
	}{
		{name: "an emitter with no optional port", emitter: plainEmitter{}, ports: false, declares: false},
		{name: "an emitter with every optional port", emitter: portedEmitter{declares: true}, ports: true, declares: true},
		{name: "an emitter that declares no Null type", emitter: portedEmitter{declares: false}, ports: true, declares: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			capabilities := emit.CapabilitiesOf(testCase.emitter)

			require.Equal(t, testCase.ports, capabilities.TypeDefaults != nil)
			require.Equal(t, testCase.ports, capabilities.NullElements != nil)
			require.Equal(t, testCase.ports, capabilities.Checker != nil)
			require.Equal(t, testCase.ports, capabilities.Preparer != nil)
			require.Equal(t, testCase.ports, capabilities.NullType != nil)
			require.Equal(t, testCase.ports, capabilities.Reserver != nil)
			require.Equal(t, testCase.declares, capabilities.DeclaresNullType())
		})
	}
}
