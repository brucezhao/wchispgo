package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestViewModes(t *testing.T) {
	a := &app{
		wchispPath:      "wchisp",
		pythonPath:      "python3",
		resetAfterFlash: true,
		status:          "就绪",
	}
	tt := ui.NewTester(a.view, 900, 720)

	if !tt.HasText("普通烧录模式") || !tt.HasText("开始烧录") {
		t.Fatalf("normal mode texts: %q", tt.Texts())
	}
	if err := tt.Click("OTA 烧录"); err != nil {
		t.Fatal(err)
	}
	if a.mode != 1 {
		t.Fatalf("mode = %d after clicking the OTA segment", a.mode)
	}
	if !tt.HasText("OTA 出厂烧录模式") || !tt.HasText("编译并烧录") ||
		!tt.HasText("编译固件") || !tt.HasText("Python 路径") {
		t.Fatalf("OTA mode texts: %q", tt.Texts())
	}
	if err := tt.Click("普通烧录"); err != nil {
		t.Fatal(err)
	}
	if a.mode != 0 || !tt.HasText("选择固件…") {
		t.Fatalf("mode = %d, texts %q", a.mode, tt.Texts())
	}
}

func TestLogSinkLinesAndProgress(t *testing.T) {
	s := &logSink{}
	if _, err := s.Write([]byte("\x1b[34m[INFO]\x1b[0m hello\nprogress 50%\rprogress 100%\nnext")); err != nil {
		t.Fatal(err)
	}
	s.flush()

	want := []string{"[INFO] hello", "progress 100%", "next"}
	got := s.drain()
	if len(got) != len(want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestNormalFlashCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	dir := t.TempDir()
	firmware := filepath.Join(dir, "firmware.bin")
	if err := os.WriteFile(firmware, []byte("fw"), 0o644); err != nil {
		t.Fatal(err)
	}
	wchisp := fakeWchisp(t, dir)

	cfg := jobConfig{wchispPath: wchisp, firmwarePath: firmware, resetAfterFlash: true}
	var out bytes.Buffer
	if err := runNormalFlash(context.Background(), &out, cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "CALL: flash "+firmware) {
		t.Fatalf("log = %q", out.String())
	}

	out.Reset()
	cfg.resetAfterFlash = false
	if err := runNormalFlash(context.Background(), &out, cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "CALL: flash --no-reset "+firmware) {
		t.Fatalf("log = %q", out.String())
	}
}

func TestOTAFlashSequence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	project := t.TempDir()
	obj := filepath.Join(project, "firmware", "obj")
	if err := os.MkdirAll(obj, 0o755); err != nil {
		t.Fatal(err)
	}
	hexPath := filepath.Join(obj, "CollarFactory.hex")
	dataPath := filepath.Join(obj, "CollarFactoryData.bin")
	if err := os.WriteFile(hexPath, []byte(":00000001FF\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataPath, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := jobConfig{wchispPath: fakeWchisp(t, t.TempDir()), projectDir: project}
	var out bytes.Buffer
	if err := runOTAFlash(context.Background(), &out, cfg); err != nil {
		t.Fatal(err)
	}
	log := out.String()
	flash := strings.Index(log, "CALL: flash --no-reset "+hexPath)
	eeprom := strings.Index(log, "CALL: eeprom write "+dataPath)
	reset := strings.Index(log, "CALL: reset")
	if flash < 0 || eeprom < 0 || reset < 0 {
		t.Fatalf("missing step in log:\n%s", log)
	}
	if !(flash < eeprom && eeprom < reset) {
		t.Fatalf("steps out of order (%d, %d, %d):\n%s", flash, eeprom, reset, log)
	}
}

func TestBuildScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a Python script")
	}
	if _, err := resolveExecutable("python3", "Python"); err != nil {
		t.Skip("python3 not available")
	}
	project := t.TempDir()
	tools := filepath.Join(project, "tools")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(tools, "build_ota.py")
	const source = `from pathlib import Path
obj = Path("firmware/obj")
obj.mkdir(parents=True, exist_ok=True)
(obj / "CollarFactory.hex").write_text(":00000001FF\n")
(obj / "CollarFactoryData.bin").write_bytes(b"\xff" * 16)
(obj / "CollarFirmware_A.ota").write_bytes(b"ota")
print("OTA_BUILD_OK version=9.9.9")
`
	if err := os.WriteFile(script, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := jobConfig{pythonPath: "python3", projectDir: project}
	var out bytes.Buffer
	if err := runBuild(context.Background(), &out, cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "OTA_BUILD_OK version=9.9.9") {
		t.Fatalf("log = %q", out.String())
	}
	for _, name := range []string{"CollarFactory.hex", "CollarFactoryData.bin"} {
		if !fileExists(filepath.Join(project, "firmware", "obj", name)) {
			t.Fatalf("%s was not created", name)
		}
	}
}

func fakeWchisp(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "wchisp")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho \"CALL: $*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
