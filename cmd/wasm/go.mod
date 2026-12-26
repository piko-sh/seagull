module seagull.sh/seagull/cmd/wasm

go 1.27.0

require (
	github.com/stretchr/testify v1.12.1
	piko.sh/safedisk v0.4.0
	seagull.sh/seagull v0.0.0-alpha.10
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	go.uber.org/goleak v1.3.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/tools v0.53.1-0.20261126161324-9b1bd87ef490 // indirect
	piko.sh/goastutil v0.2.0 // indirect
	piko.sh/safeconv v0.2.0 // indirect
)

replace seagull.sh/seagull => ../..
