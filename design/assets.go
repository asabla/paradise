// Package design exposes the canonical web tokens and brand marks.
package design

import "embed"

// Assets contains the styles and marks used by the portal.
//
//go:embed tokens.css brand/mark.svg brand/mark-dark.svg
var Assets embed.FS
