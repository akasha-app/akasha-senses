// Package skills bundles the agent skills that akasha-senses installs.
package skills

import "embed"

//go:embed akasha-senses/SKILL.md
var Files embed.FS
