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

package pipeline_test

import (
	"context"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

type recordingCodeEmitter struct {
	queries   []*sqlmodel.AnalysedQuery
	catalogue *sqlmodel.Catalogue
}

func (emitter *recordingCodeEmitter) Emit(_ context.Context, request *emit.Request) ([]gomodel.GeneratedFile, error) {
	emitter.catalogue = request.Catalogue
	emitter.queries = request.Queries
	return nil, nil
}
