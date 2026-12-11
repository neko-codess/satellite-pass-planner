// Package data embeds the demo scenario and TLE snapshot into the binary,
// so the API container needs no files on disk and the demo always works,
// even if CelesTrak is unreachable.
package data

import _ "embed"

//go:embed demo-tles.txt
var DemoTLEs string

//go:embed demo-scenario.json
var DemoScenario []byte
