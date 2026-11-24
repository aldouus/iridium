package theme

import _ "embed"

//go:embed data/monochrome.json
var monochromeJSON []byte

//go:embed data/monochrome-light.json
var monochromeLightJSON []byte

//go:embed data/monochrome-accent.json
var monochromeAccentJSON []byte
