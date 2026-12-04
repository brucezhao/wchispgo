package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// app is all the state the window shows. The view is a function of it.
type app struct {
	win *mygo.Window

	// mode is 0 for a plain firmware flash, 1 for the OTA factory build.
	mode int

	firmwarePath string
	projectDir   string
	wchispPath   string
	pythonPath   string

	resetAfterFlash bool

	// busy is true while a build or flash command runs.
	busy      bool
	status    string
	statusErr bool

	logLines  []string
	logScroll ui.ScrollState

	hexPath      string
	dataPath     string
	otaPath      string
	hexOK        bool
	dataOK       bool
	otaOK        bool
	outputsReady bool
}

// defaultProjectDir is used when it exists, so the OTA page works without
// picking the project every time. WCHISPGO_PROJECT overrides it.
func defaultProjectDir() string {
	candidates := []string{
		os.Getenv("WCHISPGO_PROJECT"),
		"/home/bruce/Work/Source/MCU/CH582F/collar_ch582",
	}
	for _, dir := range candidates {
		if dir != "" && fileExists(filepath.Join(dir, "tools", "build_ota.py")) {
			return dir
		}
	}
	return ""
}

func newApp() *app {
	a := &app{
		projectDir:      defaultProjectDir(),
		wchispPath:      "wchisp",
		pythonPath:      "python3",
		resetAfterFlash: true,
		status:          "就绪",
	}
	a.refreshOutputs()
	return a
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// refreshOutputs recomputes the OTA output paths. It runs on the main
// thread, only when the project changes or a job finishes.
func (a *app) refreshOutputs() {
	a.hexPath, a.dataPath, a.otaPath = "", "", ""
	a.hexOK, a.dataOK, a.otaOK, a.outputsReady = false, false, false, false
	if a.projectDir == "" {
		return
	}
	obj := filepath.Join(a.projectDir, "firmware", "obj")
	a.hexPath = filepath.Join(obj, "CollarFactory.hex")
	a.dataPath = filepath.Join(obj, "CollarFactoryData.bin")
	a.otaPath = filepath.Join(obj, "CollarFirmware_A.ota")
	a.hexOK = fileExists(a.hexPath)
	a.dataOK = fileExists(a.dataPath)
	a.otaOK = fileExists(a.otaPath)
	a.outputsReady = a.hexOK && a.dataOK
}

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "WchispGo — WCH ISP 烧录工具",
			Width:     900,
			Height:    720,
			MinWidth:  720,
			MinHeight: 560,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
