// Package packs embeds the SeniorKit stack packs so the CLI ships them inside
// a single static binary. Each top-level directory is one pack and must hold a
// pack.yaml. Adding a stack means adding a directory here and listing it below.
package packs

import "embed"

// FS holds every pack directory and the pack JSON Schema.
//
//go:embed all:typescript all:go all:python all:java all:c all:cpp all:csharp all:rust all:php all:kotlin all:swift all:dart all:gha all:shell all:solidity all:graphql all:sql all:web all:generic all:schema
var FS embed.FS
