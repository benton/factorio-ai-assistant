// Package factoriomcp embeds the mod's Lua library for the soft-mod injector.
package factoriomcp

import "embed"

// Lib holds fmcp/*.lua, the code a save carries as a soft-mod.
//
//go:embed fmcp/*.lua
var Lib embed.FS
