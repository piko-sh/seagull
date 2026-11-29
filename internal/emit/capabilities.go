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

package emit

// Capabilities holds the optional emitter ports. An unsupported port is nil.
type Capabilities struct {
	// TypeDefaults supplies the emitter's default type slots.
	TypeDefaults TypeDefaulterPort

	// NullElements says whether the driver binds NULL elements.
	NullElements NullElementBinderPort

	// Checker refuses the queries or settings the driver cannot serve.
	Checker CheckerPort

	// Preparer binds the checker and the writer for the same request.
	Preparer PackagePreparer

	// NullType says whether the emitter declares the generated Null type.
	NullType NullTypePort

	// Reserver names the identifiers the emitter's generated code uses.
	Reserver ReserverPort
}

// CapabilitiesOf resolves the optional ports an emitter implements.
//
// Takes emitter (EmitterPort) which is the emitter.
//
// Returns Capabilities which holds each port the emitter implements, and nil for the
// rest.
func CapabilitiesOf(emitter EmitterPort) Capabilities {
	return Capabilities{
		TypeDefaults: optionalPort[TypeDefaulterPort](emitter),
		NullElements: optionalPort[NullElementBinderPort](emitter),
		Checker:      optionalPort[CheckerPort](emitter),
		Preparer:     packagePreparerFor(emitter),
		NullType:     optionalPort[NullTypePort](emitter),
		Reserver:     optionalPort[ReserverPort](emitter),
	}
}

// packagePreparerFor resolves preparation for the concrete emitter. An embedded emitter
// receives the outer owner too, so its promoted method can decline to bypass the outer
// type's Check or Emit.
//
// Takes emitter (EmitterPort) which is the concrete emitter.
//
// Returns PackagePreparer which prepares a request, or nil when the emitter has no
// PreparerFor method.
func packagePreparerFor(emitter EmitterPort) PackagePreparer {
	provider, ok := emitter.(interface {
		PreparerFor(EmitterPort) PackagePreparer
	})
	if !ok {
		return nil
	}
	return provider.PreparerFor(emitter)
}

// DeclaresNullType reports whether the emitter takes nullable values as the generated
// Null type.
//
// Returns bool which is true when it implements NullTypePort and says it does.
func (c *Capabilities) DeclaresNullType() bool {
	return c.NullType != nil && c.NullType.DeclaresNullType()
}

// optionalPort returns the emitter as a port when it implements it.
//
// Takes emitter (EmitterPort) which is the emitter.
//
// Returns P which is the port, or nil when the emitter does not implement it.
func optionalPort[P any](emitter EmitterPort) P {
	implemented, implements := emitter.(P)
	if !implements {
		var none P
		return none
	}
	return implemented
}
