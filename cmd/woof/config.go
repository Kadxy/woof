package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/Kadxy/woof/schemas"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type Settings struct {
	Agent struct {
		Prompt string `toml:"prompt"`
	} `toml:"agent"`
	Bark struct {
		Server         string `toml:"server"`
		TimeoutSeconds int    `toml:"timeout_seconds"`
		DeviceKey      string `toml:"device_key"`
		Encryption     *struct {
			Mode string `toml:"mode"`
			Key  string `toml:"key"`
		} `toml:"encryption"`
		Defaults BarkDefaults `toml:"defaults"`
	} `toml:"bark"`
}

// BarkDefaults holds default Bark /push fields from [bark.defaults].
type BarkDefaults struct {
	Group     string `toml:"group"     json:"group,omitempty"`
	Level     string `toml:"level"     json:"level,omitempty"`
	Volume    *int   `toml:"volume"    json:"volume,omitempty"`
	Sound     string `toml:"sound"     json:"sound,omitempty"`
	SoundURL  string `toml:"soundUrl"  json:"soundUrl,omitempty"`
	Call      string `toml:"call"      json:"call,omitempty"`
	Icon      string `toml:"icon"      json:"icon,omitempty"`
	Image     string `toml:"image"     json:"image,omitempty"`
	Badge     *int   `toml:"badge"     json:"badge,omitempty"`
	URL       string `toml:"url"       json:"url,omitempty"`
	Action    string `toml:"action"    json:"action,omitempty"`
	IsArchive string `toml:"isArchive" json:"isArchive,omitempty"`
	TTL       *int   `toml:"ttl"       json:"ttl,omitempty"`
}

const schemaResource = "settings.schema.json"

func validateSchema(ref string, v any) error {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemas.Settings))
	if err != nil {
		return err
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource(schemaResource, doc); err != nil {
		return err
	}
	s, err := c.Compile(ref)
	if err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		return err
	}
	return s.Validate(inst)
}

func loadSettings() (Settings, error) {
	var s Settings
	dir := strings.TrimSpace(os.Getenv("WOOF_DIR"))
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return s, err
		}
		dir = filepath.Join(home, ".woof")
	}
	data, err := os.ReadFile(filepath.Join(dir, "settings.toml"))
	if err != nil {
		return s, fmt.Errorf("read settings.toml: %w", err)
	}
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return s, fmt.Errorf("parse settings.toml: %w", err)
	}
	if err := validateSchema(schemaResource, raw); err != nil {
		return s, fmt.Errorf("invalid settings.toml: %w", err)
	}
	if err := toml.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("parse settings.toml: %w", err)
	}
	s.Bark.Server = strings.TrimRight(s.Bark.Server, "/")
	return s, nil
}
