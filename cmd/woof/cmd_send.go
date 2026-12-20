package main

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/pflag"
)

const sendUsageHeader = `Usage:
  woof send [flags] [body]
  woof send [flags] <title> <body>

Examples:
  woof send "Deploy done" "v1.2.0 is live"
  woof send -u "Need decision" "Drop old table?"
  woof send -t "Summary" --markdown "**All 42 tests passed**"

Flags:
`

func runSend(args []string, stdout io.Writer) error {
	cfg, cfgErr := loadSettings()
	payload := BarkPayload{BarkDefaults: cfg.Bark.Defaults}

	fs := pflag.NewFlagSet("woof send", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.SortFlags = false

	fs.StringVarP(&payload.Title, "title", "t", "", "Notification `title`")
	fs.StringVar(&payload.Subtitle, "subtitle", "", "Notification `subtitle`")
	fs.StringVarP(&payload.Body, "body", "b", "", "Notification body `text`")
	fs.StringVar(&payload.Markdown, "markdown", "", "Markdown `text` (overrides body)")
	fs.StringVar(&payload.Copy, "copy", "", "Custom `text` copied when copying notification")
	fs.StringVar(&payload.ID, "id", "", "Unique `id` for in-place update")
	urgent := fs.BoolP("urgent", "u", false, "Shorthand for --level timeSensitive")
	fs.StringVarP(&payload.Level, "level", "l", payload.Level, "Interruption `level`: active | timeSensitive | passive | critical")
	volume := fs.Int("volume", 0, "Alert volume (`0-10`) for level=critical")
	fs.StringVarP(&payload.Sound, "sound", "s", payload.Sound, "Ringtone `name` (e.g. minuet)")
	fs.StringVar(&payload.SoundURL, "sound-url", payload.SoundURL, "Custom .caf audio `url` (<=30s, <=6MB)")
	call := fs.Bool("call", false, "Repeat ringtone for 30s")
	fs.StringVarP(&payload.Group, "group", "g", payload.Group, "Notification group `name`")
	fs.StringVar(&payload.Icon, "icon", payload.Icon, "Custom icon `url` (http/https)")
	fs.StringVar(&payload.Image, "image", payload.Image, "Attachment image `url` (http/https)")
	badge := fs.Int("badge", 0, "App icon badge `n` (0 clears)")
	fs.StringVar(&payload.URL, "url", payload.URL, "Tap target `url` (\"\" clears default)")
	fs.StringVar(&payload.Action, "action", payload.Action, "Tap `action`: alert | none")
	fs.StringVar(&payload.IsArchive, "is-archive", payload.IsArchive, "Archive in Bark history: `1|0` (1=save, 0=no)")
	ttl := fs.Int("ttl", 0, "Retention time in `seconds` for archived push (>=1)")
	dryRun := fs.Bool("dry-run", false, "Print request JSON (key masked) without sending")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			_, _ = fmt.Fprint(stdout, sendUsageHeader, fs.FlagUsages())
			return nil
		}
		return err
	}
	if cfgErr != nil {
		return cfgErr
	}

	switch pos := fs.Args(); len(pos) {
	case 0:
	case 1:
		if !fs.Changed("body") && !fs.Changed("markdown") {
			payload.Body = pos[0]
		} else if !fs.Changed("title") {
			payload.Title = pos[0]
		} else {
			return fmt.Errorf("unexpected argument %q", pos[0])
		}
	case 2:
		if fs.Changed("title") || fs.Changed("body") {
			return errors.New("cannot combine 2 positional arguments with --title or --body")
		}
		payload.Title, payload.Body = pos[0], pos[1]
	default:
		return fmt.Errorf("too many positional arguments (got %d, want at most 2)", len(pos))
	}

	if *urgent && !fs.Changed("level") {
		payload.Level = "timeSensitive"
	}
	if fs.Changed("volume") {
		payload.Volume = volume
	}
	if fs.Changed("badge") {
		payload.Badge = badge
	}
	if fs.Changed("ttl") {
		payload.TTL = ttl
	}
	if fs.Changed("call") {
		payload.Call = ""
		if *call {
			payload.Call = "1"
		}
	}

	if err := validateSchema(schemaResource+"#/properties/bark/properties/defaults", payload.BarkDefaults); err != nil {
		return fmt.Errorf("invalid send options: %w", err)
	}
	if payload.Body == "" && payload.Markdown == "" && payload.Title == "" {
		return errors.New("nothing to send: provide body, --markdown, or --title")
	}

	wire := payload
	if cfg.Bark.Encryption != nil {
		var err error
		if wire, err = sealPayload(cfg.Bark.Encryption.Mode, cfg.Bark.Encryption.Key, payload); err != nil {
			return err
		}
	}
	wire.DeviceKey = cfg.Bark.DeviceKey

	endpoint := cfg.Bark.Server + "/push"
	if *dryRun {
		printDryRun(stdout, endpoint, wire)
		return nil
	}
	return postBark(endpoint, wire, time.Duration(cfg.Bark.TimeoutSeconds)*time.Second)
}
