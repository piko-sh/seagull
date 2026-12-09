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

package minibqemit

const (
	// fileSource is the template of the generated file.
	fileSource = `{{.Header}}

package {{.Package}}

import (
	"context"
	"fmt"
{{- if .UsesTime}}
	"time"
{{- end}}
)
{{define "arguments"}}{{if .Params}}, {{.ParamsArgument}} {{.Params}}{{else}}{{range .Parameters}}, {{.Name}} {{.Type}}{{end}}{{end}}{{end}}
{{- define "bindings"}}map[string]any{ {{- range .Parameters}}{{printf "%q" .Key}}: {{.Value}}, {{end -}} }{{end}}

type Runner interface {
	Run(ctx context.Context, sql string, parameters map[string]any) ([][]any, error)
}

type Queries struct {
	runner Runner
}

func New(runner Runner) *Queries {
	return &Queries{runner: runner}
}
{{range .Methods}}{{$method := .}}
{{- if .Params}}
type {{.Params}} struct {
{{- range .Parameters}}
	{{.Name}} {{.Type}}
{{- end}}
}
{{end}}
{{- if .Row}}
type {{.Row}} struct {
{{- range .Columns}}
	{{.Name}} {{.Type}}
{{- end}}
}

func ({{$.Receiver}} *Queries) {{.Name}}(ctx context.Context{{template "arguments" .}}) ([]{{.Row}}, error) {
	rows, err := {{$.Receiver}}.runner.Run(ctx, {{printf "%q" .SQL}}, {{template "bindings" .}})
	if err != nil {
		return nil, fmt.Errorf("{{.Name}}: %w", err)
	}
	result := make([]{{.Row}}, 0, len(rows))
	for _, row := range rows {
		if len(row) != {{len .Columns}} {
			return nil, fmt.Errorf("{{.Name}}: a row has %d values, want {{len .Columns}}", len(row))
		}
		var item {{.Row}}
{{- range $index, $column := .Columns}}
		if err := {{if $column.Nullable}}assignNullable{{else}}assign{{end}}(row[{{$index}}], &item.{{$column.Name}}); err != nil {
			return nil, fmt.Errorf("{{$method.Name}} column {{$column.Key}}: %w", err)
		}
{{- end}}
		result = append(result, item)
	}
	return result, nil
}
{{else}}
func ({{$.Receiver}} *Queries) {{.Name}}(ctx context.Context{{template "arguments" .}}) error {
	if _, err := {{$.Receiver}}.runner.Run(ctx, {{printf "%q" .SQL}}, {{template "bindings" .}}); err != nil {
		return fmt.Errorf("{{.Name}}: %w", err)
	}
	return nil
}
{{end}}{{end}}
func assign[T any](value any, target *T) error {
	typed, ok := value.(T)
	if !ok {
		return fmt.Errorf("got %T, want %T", value, *target)
	}
	*target = typed
	return nil
}

func assignNullable[T any](value any, target **T) error {
	if value == nil {
		*target = nil
		return nil
	}
	typed, ok := value.(T)
	if !ok {
		return fmt.Errorf("got %T, want %T", value, typed)
	}
	*target = &typed
	return nil
}
`
)
