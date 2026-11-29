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

package pipeline

import (
	"context"
	"fmt"
	"path"
	"sort"

	"seagull.sh/seagull/internal/analyse"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/directive/syntax"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/parallel"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/sqlmodel"
)

// queryFileRange owns the blocks split from a single input file and records their
// exclusive upper bound in the batch's ordered query indices.
type queryFileRange struct {
	// name identifies the source file.
	name string

	// blocks holds the file's query blocks in source order.
	blocks []sqlfile.QueryBlock

	// truncatedLine identifies the first truncated line, or is zero for a complete file.
	truncatedLine int

	// end is the exclusive upper bound of the file's block indexes in the batch.
	end int
}

// blockResult holds everything one query contributes to the ordered analysis.
type blockResult struct {
	// query holds the analysed query, or nil when analysis failed.
	query *sqlmodel.AnalysedQuery

	// facts holds the block's declarations and resolved SQL facts.
	facts analyse.BlockFacts

	// diagnostics holds findings for the block in source order.
	diagnostics []diag.SourceError
}

// queryBatch holds the fixed inputs to analysing a bounded group of files.
type queryBatch struct {
	// analyser resolves each query block.
	analyser *analyse.QueryAnalyser

	// reader reads query files in the calling goroutine.
	reader sqlfile.FileReader

	// directory names the directory containing the query files.
	directory string

	// syntax supplies lexical rules and directive prefixes for splitting files.
	syntax sqlfile.QuerySyntax

	// maxQueries limits the total number of blocks read across batches.
	maxQueries int

	// workers limits the number of concurrently analysed blocks.
	workers int
}

// run reads the files and analyses their independent blocks. Only the caller touches the
// reader, resource budget and result collector.
//
// Takes filenames ([]string) which lists the files in processing order.
// Takes analysed (*analysis) which receives the batch's ordered results.
//
// Returns error which reports an unreadable file, cancellation or a query limit
// violation.
func (b *queryBatch) run(ctx context.Context, filenames []string, analysed *analysis) error {
	files := make([]queryFileRange, 0, len(filenames))
	count := 0
	for _, filename := range filenames {
		filePath := path.Join(b.directory, filename)
		content, err := b.reader.ReadFile(ctx, filePath)
		if err != nil {
			return fmt.Errorf("reading query file %s: %w", filePath, err)
		}
		blocks, line := sqlfile.SplitQueryFile(content, b.syntax)
		analysed.blocks += len(blocks)
		if analysed.blocks > b.maxQueries {
			return fmt.Errorf("more than %d query blocks: %w", b.maxQueries, fault.ErrLimit)
		}
		count += len(blocks)
		files = append(files, queryFileRange{name: filename, blocks: blocks, truncatedLine: line, end: count})
	}
	results, err := parallel.Map(count, b.workers, func(i int) (blockResult, error) {
		if err := ctx.Err(); err != nil {
			return blockResult{}, err
		}
		fileIndex := sort.Search(len(files), func(j int) bool { return files[j].end > i })
		file := &files[fileIndex]
		first := file.end - len(file.blocks)
		query, facts, ds := b.analyser.AnalyseBlock(ctx, file.blocks[i-first], file.name)
		return blockResult{query: query, facts: facts, diagnostics: ds}, nil
	})
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.truncatedLine > 0 {
			analysed.collector.add(syntax.TruncatedTextDiagnostic(diagbuild.NewErrorBuilder(file.name), file.truncatedLine, "the query file"))
		}
		for i := range file.blocks {
			analysed.recordBlock(&results[i])
		}
		results = results[len(file.blocks):]
	}
	return nil
}

// recordBlock merges one finished block at its original source position.
//
// Takes block (*blockResult) which contains the block's query, facts and diagnostics.
func (a *analysis) recordBlock(block *blockResult) {
	a.recordDeclarations(block.query, &block.facts)
	a.collector.add(block.diagnostics...)
	failed := fault.HasErrors(block.diagnostics)
	if block.query == nil {
		if failed {
			a.failedBlocks++
		}
		return
	}
	a.queries = append(a.queries, block.query)
	a.facts = append(a.facts, block.facts)
	if failed {
		a.refuse(block.query)
	}
}
