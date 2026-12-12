package cli

import _ "embed"

//go:embed SKILL.md
var skillDoc string

// SkillDoc returns the embedded agent skill markdown.
func SkillDoc() string { return skillDoc }
