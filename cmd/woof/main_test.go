package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func setupTestEnv(t *testing.T, settingsTOML string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("WOOF_DIR", dir)
	t.Setenv("WOOF_DISABLED", "")
	if settingsTOML != "" {
		if err := os.WriteFile(filepath.Join(dir, "settings.toml"), []byte(settingsTOML), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestValidation(t *testing.T) {
	// Schema-driven config validation cases
	for _, tc := range []struct {
		name string
		toml string
		want string
	}{
		{"missing server", "[bark]\ndevice_key = \"rawKey123\"\ntimeout_seconds = 10\n", "server"},
		{"invalid server", "[bark]\nserver = \"api.day.app\"\ndevice_key = \"rawKey123\"\ntimeout_seconds = 10\n", "server"},
		{"missing device_key", "[bark]\nserver = \"https://api.day.app\"\ntimeout_seconds = 10\n", "device_key"},
		{"missing timeout_seconds", "[bark]\nserver = \"https://api.day.app\"\ndevice_key = \"rawKey123\"\n", "timeout_seconds"},
		{"url in device_key", "[bark]\nserver = \"https://api.day.app\"\ndevice_key = \"https://api.day.app/AbCdEf123\"\ntimeout_seconds = 10\n", "device_key"},
		{"unknown top-level field", "server = \"https://api.day.app\"\n", "additional properties"},
		{"unknown defaults key", "[bark]\nserver = \"https://api.day.app\"\ndevice_key = \"k1\"\ntimeout_seconds = 10\n[bark.defaults]\nis_archive = \"1\"\n", "is_archive"},
		{"invalid encryption key length", "[bark]\nserver = \"https://api.day.app\"\ndevice_key = \"k1\"\ntimeout_seconds = 10\n[bark.encryption]\nmode = \"cbc\"\nkey = \"short\"\n", "key"},
	} {
		setupTestEnv(t, tc.toml)
		var out, errOut bytes.Buffer
		if code := run([]string{"send", "hi"}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("%s: code=%d stderr=%q, want substring %q", tc.name, code, errOut.String(), tc.want)
		}
	}

	// Schema-driven CLI override & positional argument validation cases
	setupTestEnv(t, "[bark]\nserver = \"https://api.day.app\"\ndevice_key = \"k1\"\ntimeout_seconds = 10\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"send", "hi", "--volume", "11"}, "volume"},
		{[]string{"send", "hi", "--badge", "-1"}, "badge"},
		{[]string{"send", "hi", "--ttl", "0"}, "ttl"},
		{[]string{"send", "hi", "--action", "bogus"}, "action"},
		{[]string{"send", "hi", "--icon", "ftp://bad"}, "icon"},
		{[]string{"send", "-t", "A", "B", "C"}, "cannot combine 2 positional"},
	} {
		var out, errOut bytes.Buffer
		if code := run(tc.args, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("args=%v: code=%d stderr=%q, want substring %q", tc.args, code, errOut.String(), tc.want)
		}
	}
}

func TestSendAllBarkFields(t *testing.T) {
	var gotPath string
	var gotPayload map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotPayload)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer srv.Close()

	setupTestEnv(t, `
[bark]
server = "`+srv.URL+`"
device_key = "secretKey123456"
timeout_seconds = 10

[bark.defaults]
group = "default-grp"
sound = "bell"
url = "https://example.com"
isArchive = "1"
`)

	var out, errOut bytes.Buffer
	code := run([]string{
		"send", "Deploy Done", "v1.0.0 live",
		"-u",
		"--subtitle", "prod-us",
		"--sound", "alarm",
		"--sound-url", "https://example.com/tts/done.caf",
		"--call",
		"--badge", "3",
		"--volume", "8",
		"--icon", "https://example.com/i.png",
		"--image", "https://example.com/img.png",
		"--is-archive", "0",
		"--ttl", "300",
		"--copy", "v1.0.0",
		"--action", "alert",
		"--id", "msg-42",
	}, &out, &errOut)

	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, errOut.String())
	}
	if gotPath != "/push" {
		t.Fatalf("path=%q, want /push", gotPath)
	}

	checks := map[string]any{
		"device_key": "secretKey123456",
		"title":      "Deploy Done",
		"subtitle":   "prod-us",
		"body":       "v1.0.0 live",
		"level":      "timeSensitive",
		"group":      "default-grp",
		"sound":      "alarm",
		"soundUrl":   "https://example.com/tts/done.caf",
		"url":        "https://example.com",
		"call":       "1",
		"isArchive":  "0",
		"copy":       "v1.0.0",
		"icon":       "https://example.com/i.png",
		"image":      "https://example.com/img.png",
		"action":     "alert",
		"id":         "msg-42",
	}
	for k, want := range checks {
		if gotPayload[k] != want {
			t.Errorf("payload[%q] = %#v, want %#v", k, gotPayload[k], want)
		}
	}
	if gotPayload["badge"] != float64(3) || gotPayload["volume"] != float64(8) || gotPayload["ttl"] != float64(300) {
		t.Errorf("badge=%v volume=%v ttl=%v, want 3, 8, 300", gotPayload["badge"], gotPayload["volume"], gotPayload["ttl"])
	}
}

func TestEncryptionOfficialVectorAndModes(t *testing.T) {
	// Official test vector from https://bark.day.app/encryption.md
	got, err := encryptBarkWithIV(
		"cbc",
		[]byte("1234567890123456"),
		[]byte("1234567890123456"),
		[]byte(`{"body": "test", "sound": "birdsong"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	const wantOfficial = "+aPt5cwN9GbTLLSFri60l3h1X00u/9j1FENfWiTxhNHVLGU+XoJ15JJG5W/d/yf0"
	if got != wantOfficial {
		t.Fatalf("official CBC vector mismatch:\n got: %s\nwant: %s", got, wantOfficial)
	}

	// End-to-end GCM push verification
	var wire map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &wire)
		_, _ = w.Write([]byte(`{"code":200}`))
	}))
	defer srv.Close()

	key := "0123456789abcdef0123456789abcdef" // 32 bytes -> AES-256-GCM
	setupTestEnv(t, `
[bark]
server = "`+srv.URL+`"
device_key = "keyA"
timeout_seconds = 10

[bark.encryption]
mode = "gcm"
key = "`+key+`"

[bark.defaults]
group = "sec-box"
url = "https://example.com"
`)

	var out, errOut bytes.Buffer
	if code := run([]string{"send", "Secret", "top secret body", "-u", "--id", "n-1"}, &out, &errOut); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, errOut.String())
	}

	for _, leaked := range []string{"title", "body", "group", "url", "level"} {
		if _, exists := wire[leaked]; exists {
			t.Fatalf("outer wire leaked plaintext field %q: %#v", leaked, wire)
		}
	}
	if wire["device_key"] != "keyA" || wire["id"] != "n-1" {
		t.Fatalf("unexpected outer routing fields: %#v", wire)
	}
	ivStr, _ := wire["iv"].(string)
	ctB64, _ := wire["ciphertext"].(string)
	if len(ivStr) != 12 {
		t.Fatalf("gcm iv length = %d, want 12", len(ivStr))
	}

	rawCT, err := base64.StdEncoding.DecodeString(ctB64)
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := aes.NewCipher([]byte(key))
	gcm, _ := cipher.NewGCM(blk)
	plain, err := gcm.Open(nil, []byte(ivStr), rawCT, nil)
	if err != nil {
		t.Fatalf("gcm decrypt failed: %v", err)
	}
	var inner map[string]any
	if err := json.Unmarshal(plain, &inner); err != nil {
		t.Fatal(err)
	}
	if inner["title"] != "Secret" || inner["body"] != "top secret body" || inner["level"] != "timeSensitive" || inner["group"] != "sec-box" {
		t.Fatalf("unexpected decrypted inner payload: %#v", inner)
	}
}

func TestSendDryRunMasking(t *testing.T) {
	setupTestEnv(t, "[bark]\nserver = \"https://my.bark.app\"\ndevice_key = \"abcdefgh12345678\"\ntimeout_seconds = 10\n[bark.defaults]\nurl = \"https://example.com\"\n")

	var out, errOut bytes.Buffer
	code := run([]string{"send", "Build Failed", "line1\nline2", "--dry-run"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, errOut.String())
	}
	s := out.String()
	if !strings.Contains(s, "POST https://my.bark.app/push") {
		t.Errorf("missing endpoint in dry-run output: %s", s)
	}
	if strings.Contains(s, "abcdefgh12345678") || !strings.Contains(s, `"device_key": "****************"`) {
		t.Errorf("key not masked properly: %s", s)
	}
	if !strings.Contains(s, `"url": "https://example.com"`) {
		t.Errorf("expected configured url: %s", s)
	}
	if !strings.Contains(s, `"body": "line1\nline2"`) {
		t.Errorf("expected body: %s", s)
	}
}

func TestSendMarkdownAndURLOverrideClear(t *testing.T) {
	var gotPayload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotPayload)
		_, _ = w.Write([]byte(`{"code":200}`))
	}))
	defer srv.Close()

	setupTestEnv(t, "[bark]\nserver = \""+srv.URL+"\"\ndevice_key = \"k1\"\ntimeout_seconds = 10\n[bark.defaults]\nurl = \"https://example.com\"\n")

	var out, errOut bytes.Buffer
	code := run([]string{"send", "--markdown", "**done**", "Report", "--url", ""}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, errOut.String())
	}
	if _, ok := gotPayload["url"]; ok {
		t.Errorf("expected --url \"\" to clear default url, got %v", gotPayload["url"])
	}
	if gotPayload["title"] != "Report" || gotPayload["markdown"] != "**done**" || gotPayload["body"] != nil {
		t.Errorf("title=%v body=%v markdown=%v", gotPayload["title"], gotPayload["body"], gotPayload["markdown"])
	}
}

func TestPostBarkRejectsNonJSONHTTP200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>Cloudflare challenge</html>"))
	}))
	defer srv.Close()

	setupTestEnv(t, "[bark]\nserver = \""+srv.URL+"\"\ndevice_key = \"k1\"\ntimeout_seconds = 10\n")
	var out, errOut bytes.Buffer
	if code := run([]string{"send", "hi"}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), "unexpected bark response") {
		t.Fatalf("expected error on non-JSON 200, got code=%d stderr=%q", code, errOut.String())
	}
}

func TestInternalSessionStart(t *testing.T) {
	dir := setupTestEnv(t, "")
	var out, errOut bytes.Buffer

	// 1. empty prompt -> silent exit 0
	_ = os.WriteFile(filepath.Join(dir, "settings.toml"), []byte("[bark]\nserver = \"https://api.day.app\"\ndevice_key = \"abc\"\ntimeout_seconds = 10\n"), 0o600)
	if code := run([]string{"__internal", "session-start"}, &out, &errOut); code != 0 || out.Len() != 0 {
		t.Fatalf("empty prompt should be silent: code=%d out=%q", code, out.String())
	}

	// 2. configured prompt -> prints prompt verbatim
	_ = os.WriteFile(filepath.Join(dir, "settings.toml"), []byte("[agent]\nprompt = \"Use woof send to notify.\"\n[bark]\nserver = \"https://api.day.app\"\ndevice_key = \"abc\"\ntimeout_seconds = 10\n"), 0o600)
	out.Reset()
	if code := run([]string{"__internal", "session-start"}, &out, &errOut); code != 0 {
		t.Fatalf("code=%d", code)
	}
	if strings.TrimSpace(out.String()) != "Use woof send to notify." {
		t.Errorf("unexpected prompt output: %q", out.String())
	}

	// 3. Antigravity stdin -> protojson injectSteps
	agyStdin := `{"conversationId":"c1","artifactDirectoryPath":"/Users/me/.gemini/antigravity-cli/brain/c1","hookEventName":"SessionStart"}`
	out.Reset()
	runSessionStart(strings.NewReader(agyStdin), &out)
	var agyOut agyHookOutput
	if err := json.Unmarshal(out.Bytes(), &agyOut); err != nil {
		t.Fatalf("invalid agy json %q: %v", out.String(), err)
	}
	if len(agyOut.InjectSteps) != 1 || agyOut.InjectSteps[0].SystemMessage.SystemMessage != "Use woof send to notify." {
		t.Fatalf("unexpected agy output: %+v", agyOut)
	}

	// 4. Non-Antigravity camelCase stdin (e.g. another agent) -> plain text
	otherStdin := `{"conversationId":"c1","transcriptPath":"/Users/me/.bgy/transcript.jsonl","hookEventName":"SessionStart"}`
	out.Reset()
	runSessionStart(strings.NewReader(otherStdin), &out)
	if strings.TrimSpace(out.String()) != "Use woof send to notify." {
		t.Errorf("non-agy camelCase stdin should get plain text, got: %q", out.String())
	}

	// 5. WOOF_DISABLED=1 -> silent for plain text, {} for Antigravity
	t.Setenv("WOOF_DISABLED", "1")
	out.Reset()
	if code := run([]string{"__internal", "session-start"}, &out, &errOut); code != 0 || out.Len() != 0 {
		t.Fatalf("WOOF_DISABLED=1 should be silent: code=%d out=%q", code, out.String())
	}
	out.Reset()
	runSessionStart(strings.NewReader(agyStdin), &out)
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("WOOF_DISABLED=1 for agy should emit {}, got %q", out.String())
	}
}

func TestSchemaMatchesConfigStructs(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "schemas", "settings.schema.json"))
	if err != nil {
		t.Fatalf("read settings.schema.json: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("parse settings.schema.json: %v", err)
	}

	var check func(path string, typ reflect.Type, schemaObj map[string]any)
	check = func(path string, typ reflect.Type, schemaObj map[string]any) {
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		props, _ := schemaObj["properties"].(map[string]any)
		var schemaKeys, structKeys []string
		for k := range props {
			schemaKeys = append(schemaKeys, k)
		}
		for i := range typ.NumField() {
			tag := typ.Field(i).Tag.Get("toml")
			if tag == "" || tag == "-" {
				continue
			}
			structKeys = append(structKeys, tag)
			if sub, ok := props[tag].(map[string]any); ok {
				ft := typ.Field(i).Type
				if ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				if ft.Kind() == reflect.Struct {
					check(path+"."+tag, ft, sub)
				}
			}
		}
		slices.Sort(schemaKeys)
		slices.Sort(structKeys)
		if !slices.Equal(schemaKeys, structKeys) {
			t.Errorf("%s mismatch:\n  struct: %v\n  schema: %v", path, structKeys, schemaKeys)
		}
	}

	check("root", reflect.TypeOf(Settings{}), root)
}
