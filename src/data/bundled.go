// Package bundled makes the shared versioned data available to the Go binary.
package bundled

import (
	"embed"
	"io/fs"
)

//go:embed characters.json characterMechanics.json lightcones.json signatureLightcones.json
var sequenceFiles embed.FS

//go:embed damageMetadata.json damageRelicAffixes.json
var damageFiles embed.FS

func OpenSequence(name string) (fs.File, error) { return sequenceFiles.Open(name) }

func Open(name string) (fs.File, error) {
	if name == "damageMetadata.json" || name == "damageRelicAffixes.json" {
		return damageFiles.Open(name)
	}
	return OpenSequence(name)
}
