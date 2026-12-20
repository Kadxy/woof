package schemas

import _ "embed"

// Settings is the embedded JSON Schema for ~/.woof/settings.toml.
//
//go:embed settings.schema.json
var Settings []byte
