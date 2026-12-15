// Package brand carries the shared SubsRelay design files inside the agid binary, so the local
// dashboard uses the same tokens, marks and fonts as the website without a network request.
package brand

import "embed"

// Files holds tokens.css, theme.js, fonts.css, mark.svg, wordmark.svg and fonts/. Serve it as a
// directory: fonts.css loads fonts/ by relative URL.
//
//go:embed tokens.css theme.js fonts.css mark.svg wordmark.svg fonts
var Files embed.FS
