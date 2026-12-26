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

package preset

import (
	"maps"
	"slices"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/namespace"
)

// StyleOf returns the emitter's style, including the preset's JSON scanning destination.
//
// Takes p (*Preset) which supplies the user-visible formatting and naming choices.
// Takes packageNames (map[string]string) which supplies import names configured at run
// time.
//
// Returns emit.Style containing the settings consumed by generated files.
func StyleOf(p *Preset, packageNames map[string]string) emit.Style {
	return emit.Style{
		Header:            p.Header,
		HelperPrefix:      p.HelperPrefix,
		ErrorPrefix:       p.ErrorPrefix,
		JSONScanInto:      p.Types.JSONScanInto.NotNull,
		PackageNames:      maps.Clone(packageNames),
		QueryNames:        p.QueryNames,
		SQLConstantSuffix: p.SQLConstantSuffix,
		KeepStars:         p.KeepStars,
		StructTags:        maps.Clone(p.StructTags),
		Interface:         p.Interface,
		JSONTags:          p.JSONTags,
		EmptySlices:       p.EmptySlices,
		NullablePointers:  p.NullablePointers,
		DocComments:       p.DocComments,
		ReuseModels:       p.ReuseModels,
		AlignFields:       p.AlignFields,
		ModernIdioms:      p.ModernIdioms,
		WrapErrors:        p.WrapErrors,
	}
}

// Prefixes returns the names a dialect recognises in directive comments.
//
// Takes directives (Directives) which contains the configured directive prefixes.
//
// Returns namespace.Set holding copies of the configured directive lists.
func Prefixes(directives Directives) namespace.Set {
	return namespace.Set{Canonical: directives.Canonical, Aliases: slices.Clone(directives.Aliases), Foreign: slices.Clone(directives.Foreign)}
}
