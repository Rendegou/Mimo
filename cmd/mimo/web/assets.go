// Package web contains the dashboard served by Mimo's embedded HTTP handler.
package web

import "embed"

// Assets deliberately excludes offline prototypes and packaging resources.
//
//go:embed *.js *.css live.html mimo.png *-LICENSE.txt
var Assets embed.FS
