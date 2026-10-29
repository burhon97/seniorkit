module github.com/burhon97/senior-kit/cli

go 1.27.0

toolchain go1.27.3

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/spf13/pflag v1.0.9 // indirect
)

require (
	github.com/burhon97/senior-kit/packs v0.0.0
	github.com/spf13/cobra v1.10.2
)

// Local until the packs module is tagged; see docs/adr/0001-monorepo-layout.md.
replace github.com/burhon97/senior-kit/packs => ../packs
