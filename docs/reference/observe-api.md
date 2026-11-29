---
title: Observe API
description: "sdk/observe reports the stages of generator, migration and seed work and supplies the clock they read, while the root package carries the diagnostics API."
section: Reference
subsection: Extensions
order: 1090
---

# Observe API

The observe area of the `sdk` kit, `seagull.sh/seagull/sdk/observe`, lets a host watch the
stages of a generation, migration or seed run so that it can record tracing spans, metrics
or timings, and it supplies the clock those runs read. Seagull carries no telemetry
dependency of its own. Observer callbacks describe the stages of generator and migration
work, so they do not see the execution of generated query methods. Diagnostics, which
describe SQL problems with stable codes, severities and source locations, come from the
root package `seagull.sh/seagull` instead.

## Providers

`sdk/observe` has no provider packages, because a host supplies its own `ObserverPort`,
such as an adapter onto its tracing library. [Observe generator work](../how-to/observe-generator.md)
writes one. A run given no observer reports its stages to none, and `SystemClock` is the
default `Clock`.

The observe API is declared in [`sdk/observe/facade.go`](../../sdk/observe/facade.go), and
the diagnostics API in [`diagnostics.go`](../../diagnostics.go) in the root package.

## Exported package inventory

These declarations are the current `go doc -short` output of each package. Running
`go doc` on a name prints its doc comment.

### sdk/observe

[Package source](../../sdk/observe) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/observe)

`go doc -short` folds the stage constants into the first of them, `StageGenerate`, but
running `go doc` on the package lists every stage with what it covers.

```go
const StageGenerate = observe.StageGenerate ...
func ContextWithObserver(ctx context.Context, observer ObserverPort) context.Context
type Clock = observe.Clock
    func SystemClock() Clock
type ObserverPort = observe.ObserverPort
type Stage = observe.Stage
```

### Diagnostics in the root package

[Package source](../../diagnostics.go) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull)

`go doc -short` folds the diagnostic codes into the first of them, `CodeUnknownColumn`,
and the [diagnostic codes](diagnostics.md) page lists every one.

```go
const CodeUnknownColumn = diag.CodeUnknownColumn ...
func DidYouMean(suggestion string) string
func WriteText(w io.Writer, items []Presentation) error
type CodeInfo = diag.CodeInfo
    func Codes() []CodeInfo
    func LookupCode(code string) (CodeInfo, bool)
type ErrorSeverity = diag.ErrorSeverity
type Presentation = diag.Presentation
    func Present(diagnostic SourceError, display string, sourceLine string) Presentation
type SourceError = diag.SourceError
```

## Diagnostics

The diagnostics API describes each SQL problem a run finds and renders it for people to read. `seagull.SourceError` carries the code, severity, message, input origin, filename, position and optional suggestion. `Line` and `EndLine` are one-based. `Column` and `EndColumn` are one-based byte offsets within their line's UTF-8 text, with `EndColumn` just past the span's last byte. They are not counts of runes or UTF-16 units, so an editor that counts characters must convert them on a line that holds non-ASCII text.

`seagull.Present` produces a presentation for a source line. A line longer than 160 runes is quoted as a window of at most 160 runes around the span, cut on rune boundaries and marked with `...` where it was cut, and the carets follow the window, so a minified single-line file never fills the output. `seagull.WriteText` writes those presentations, each block as soon as it is laid out, and stops at the first write error. `seagull.DidYouMean(suggestion)` phrases a suggestion as `did you mean "title"?`, the wording diagnostics and the help line use, so that a custom renderer words it the same way. `seagull.Codes` and `seagull.LookupCode` describe the registered diagnostics.

A `Result` or `Report` retains every diagnostic up to the run's cap (`WithMaxDiagnostics`, 10,000 by default), then one Q066 summarising the rest. Its `Err()` method reports only error-severity items, because warnings and hints do not make it fail. A host that promotes warnings to errors must therefore inspect their severities itself, as `sgl vet --strict` does.

## Observer callbacks

An observer sees each stage of a run as a start and an end. `observe.ObserverPort.Start(ctx, stage, attrs...)` returns the context for the stage and an end callback receiving its final operational error or nil. The returned context can carry a parent tracing span. Seagull calls the end callback exactly once and contains observer panics and nil callbacks. A panic in `Start` or in the end callback is logged once at warning level, with its stack, through the run's logger (`seagull.ContextWithLogger`, then `WithLogger`, then `slog.Default()`), and the stage then runs on unobserved.

`seagull.WithObserver` supplies an observer for a generator, and `migrate.WithObserver` one for a migrator or seeder. Otherwise a run uses the observer `observe.ContextWithObserver` attached to the context, if any, and observes nothing when there is none.

## Clock

`observe.Clock.Now` supplies the time for generator logging, and `seagull.WithClock` sets the clock a generator uses. `observe.SystemClock()` is the default, and it is also the clock a migrator or seeder measures its recorded durations with. A fixed clock makes the generator's timing output predictable in tests.

See [errors and observability](errors-observability.md) for failure channels and [observe generator work](../how-to/observe-generator.md) for an implementation.
