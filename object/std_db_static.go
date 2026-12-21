//go:build static

package object

import "blue/consts"

const (
	duckdbAvailable = false
	duckdbHelpNote  = " (" + consts.DuckDbLinkNote + ")"
)
