package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type agyHookOutput struct {
	InjectSteps []agyInjectStep `json:"injectSteps,omitempty"`
}

type agyInjectStep struct {
	SystemMessage struct {
		SystemMessage string `json:"systemMessage"`
	} `json:"systemMessage"`
}

func isAntigravityHook(r io.Reader) bool {
	if r == nil {
		return false
	}
	if f, ok := r.(*os.File); ok {
		if fi, err := f.Stat(); err != nil || fi.Mode()&os.ModeCharDevice != 0 {
			return false
		}
	}
	var in struct {
		ArtifactDirectoryPath string `json:"artifactDirectoryPath"`
		TranscriptPath        string `json:"transcriptPath"`
	}
	if json.NewDecoder(io.LimitReader(r, 64<<10)).Decode(&in) != nil {
		return false
	}
	return strings.Contains(in.ArtifactDirectoryPath, "antigravity") ||
		strings.Contains(in.TranscriptPath, "antigravity")
}

func runSessionStart(stdin io.Reader, stdout io.Writer) {
	agy := isAntigravityHook(stdin)
	var prompt string
	if os.Getenv("WOOF_DISABLED") != "1" {
		if cfg, err := loadSettings(); err == nil {
			prompt = strings.TrimSpace(cfg.Agent.Prompt)
		}
	}
	if !agy {
		if prompt != "" {
			_, _ = fmt.Fprintln(stdout, prompt)
		}
		return
	}
	var out agyHookOutput
	if prompt != "" {
		var step agyInjectStep
		step.SystemMessage.SystemMessage = prompt
		out.InjectSteps = []agyInjectStep{step}
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(out)
}
