package theme

import _ "embed"

//go:embed data/monochrome.json
var monochromeJSON []byte

//go:embed data/monochrome-light.json
var monochromeLightJSON []byte

//go:embed data/high-contrast.json
var highContrastJSON []byte
