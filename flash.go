package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// jobConfig is a snapshot of the settings a background job uses. The job
// goroutine never reads app fields, so the view stays free to change them.
type jobConfig struct {
	wchispPath      string
	pythonPath      string
	firmwarePath    string
	projectDir      string
	resetAfterFlash bool
}

func (a *app) config() jobConfig {
	return jobConfig{
		wchispPath:      strings.TrimSpace(a.wchispPath),
		pythonPath:      strings.TrimSpace(a.pythonPath),
		firmwarePath:    strings.TrimSpace(a.firmwarePath),
		projectDir:      strings.TrimSpace(a.projectDir),
		resetAfterFlash: a.resetAfterFlash,
	}
}

func (a *app) chooseFirmware() {
	if a.win == nil {
		return
	}
	win := a.win
	defaultPath := a.firmwarePath
	if defaultPath == "" {
		defaultPath = a.projectDir
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       "选择固件文件",
			DefaultPath: defaultPath,
			Filters: []mygo.FileFilter{
				{Name: "固件文件", Extensions: []string{"bin", "hex", "elf"}},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
		})
		if err != nil {
			a.reportError(err)
			return
		}
		if len(paths) == 0 {
			return
		}
		win.Update(func() {
			a.firmwarePath = paths[0]
			a.status = "已选择固件"
			a.statusErr = false
		})
	}()
}

func (a *app) chooseProject() {
	if a.win == nil {
		return
	}
	win := a.win
	defaultPath := a.projectDir
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       "选择固件项目目录",
			DefaultPath: defaultPath,
			Directory:   true,
		})
		if err != nil {
			a.reportError(err)
			return
		}
		if len(paths) == 0 {
			return
		}
		win.Update(func() {
			a.projectDir = paths[0]
			a.refreshOutputs()
			a.status = "已选择项目目录"
			a.statusErr = false
		})
	}()
}

func (a *app) reportError(err error) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		a.status = "错误：" + err.Error()
		a.statusErr = true
		a.appendLog([]string{"✗ " + err.Error()})
	})
}

func (a *app) flashNormal() {
	cfg := a.config()
	a.startJob("普通烧录", func(ctx context.Context, log io.Writer) error {
		return runNormalFlash(ctx, log, cfg)
	})
}

func (a *app) buildOnly() {
	cfg := a.config()
	a.startJob("编译 OTA 固件", func(ctx context.Context, log io.Writer) error {
		return runBuild(ctx, log, cfg)
	})
}

func (a *app) flashOTA() {
	cfg := a.config()
	a.startJob("OTA 出厂烧录", func(ctx context.Context, log io.Writer) error {
		return runOTAFlash(ctx, log, cfg)
	})
}

func (a *app) buildAndFlash() {
	cfg := a.config()
	a.startJob("编译并烧录 OTA 固件", func(ctx context.Context, log io.Writer) error {
		if err := runBuild(ctx, log, cfg); err != nil {
			return err
		}
		return runOTAFlash(ctx, log, cfg)
	})
}

// startJob runs work in the background and streams its output into the
// log. Only the main thread touches app state, through Window.Update.
func (a *app) startJob(status string, run func(context.Context, io.Writer) error) {
	if a.busy || a.win == nil {
		return
	}
	a.busy = true
	a.status = "正在" + status + "…"
	a.statusErr = false
	a.appendLog([]string{"", "── " + status + " ──"})

	win := a.win
	go func() {
		sink := &logSink{}
		ctx := context.Background()

		var wg sync.WaitGroup
		done := make(chan struct{})
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(80 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if lines := sink.drain(); len(lines) > 0 {
						win.Update(func() { a.appendLog(lines) })
					}
				case <-done:
					return
				}
			}
		}()

		err := run(ctx, sink)
		sink.flush()
		close(done)
		wg.Wait()
		lines := sink.drain()

		win.Update(func() {
			a.appendLog(lines)
			a.busy = false
			a.refreshOutputs()
			if err != nil {
				a.status = "失败：" + err.Error()
				a.statusErr = true
				a.appendLog([]string{"✗ " + err.Error()})
				return
			}
			a.status = "完成：" + status
			a.statusErr = false
			a.appendLog([]string{"✓ " + status + " 完成"})
		})
	}()
}

func runNormalFlash(ctx context.Context, log io.Writer, cfg jobConfig) error {
	exe, err := resolveExecutable(cfg.wchispPath, "wchisp")
	if err != nil {
		return err
	}
	if err := requireFile(cfg.firmwarePath, "固件文件"); err != nil {
		return err
	}
	args := []string{"flash"}
	if !cfg.resetAfterFlash {
		args = append(args, "--no-reset")
	}
	args = append(args, cfg.firmwarePath)
	return runCommand(ctx, log, "", exe, args)
}

func runBuild(ctx context.Context, log io.Writer, cfg jobConfig) error {
	script, err := findBuildScript(cfg.projectDir)
	if err != nil {
		return err
	}
	python, err := resolveExecutable(cfg.pythonPath, "Python")
	if err != nil {
		return err
	}
	fmt.Fprintln(log, "▶ 编译 Boot + IAP + App")
	if err := runCommand(ctx, log, cfg.projectDir, python, []string{script}); err != nil {
		return err
	}
	hex, data, _ := otaOutputs(cfg.projectDir)
	if err := requireFile(hex, "Factory HEX"); err != nil {
		return fmt.Errorf("编译完成但没有生成 CollarFactory.hex：%w", err)
	}
	if err := requireFile(data, "DataFlash 元数据"); err != nil {
		return fmt.Errorf("编译完成但没有生成 CollarFactoryData.bin：%w", err)
	}
	return nil
}

func runOTAFlash(ctx context.Context, log io.Writer, cfg jobConfig) error {
	exe, err := resolveExecutable(cfg.wchispPath, "wchisp")
	if err != nil {
		return err
	}
	hex, data, _ := otaOutputs(cfg.projectDir)
	if err := requireFile(hex, "Factory HEX"); err != nil {
		return fmt.Errorf("%w（请先编译）", err)
	}
	if err := requireFile(data, "DataFlash 元数据"); err != nil {
		return fmt.Errorf("%w（请先编译）", err)
	}
	objDir := filepath.Dir(hex)

	steps := []struct {
		name string
		args []string
	}{
		{"烧录 Factory 固件", []string{"flash", "--no-reset", hex}},
		{"写入 DataFlash 元数据", []string{"eeprom", "write", data}},
		{"复位设备", []string{"reset"}},
	}
	for _, step := range steps {
		fmt.Fprintf(log, "▶ %s\n", step.name)
		if err := runCommand(ctx, log, objDir, exe, step.args); err != nil {
			return fmt.Errorf("%s失败：%w", step.name, err)
		}
	}
	return nil
}

func otaOutputs(projectDir string) (hex, data, ota string) {
	if strings.TrimSpace(projectDir) == "" {
		return "", "", ""
	}
	obj := filepath.Join(projectDir, "firmware", "obj")
	return filepath.Join(obj, "CollarFactory.hex"),
		filepath.Join(obj, "CollarFactoryData.bin"),
		filepath.Join(obj, "CollarFirmware_A.ota")
}

func findBuildScript(projectDir string) (string, error) {
	if strings.TrimSpace(projectDir) == "" {
		return "", fmt.Errorf("请先选择项目目录")
	}
	for _, rel := range []string{"tools/build_ota.py", "build_ota.py"} {
		path := filepath.Join(projectDir, rel)
		if fileExists(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("未找到 build_ota.py，应在 %s", filepath.Join(projectDir, "tools", "build_ota.py"))
}

func resolveExecutable(name, label string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("请填写 %s 路径", label)
	}
	if strings.ContainsRune(name, os.PathSeparator) {
		info, err := os.Stat(name)
		if err != nil {
			return "", fmt.Errorf("找不到 %s：%s", label, name)
		}
		if info.IsDir() {
			return "", fmt.Errorf("%s 是目录：%s", label, name)
		}
		return name, nil
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("找不到 %s 命令 %q，请填写完整路径", label, name)
	}
	return path, nil
}

func requireFile(path, label string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("请先选择%s", label)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%s不存在：%s", label, path)
	}
	if info.IsDir() {
		return fmt.Errorf("%s是目录：%s", label, path)
	}
	return nil
}

func runCommand(ctx context.Context, log io.Writer, dir, name string, args []string) error {
	fmt.Fprintf(log, "$ %s\n", commandLine(name, args))
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s 执行失败：%w", filepath.Base(name), err)
	}
	return nil
}

func commandLine(name string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteArg(name))
	for _, arg := range args {
		parts = append(parts, quoteArg(arg))
	}
	return strings.Join(parts, " ")
}

func quoteArg(arg string) string {
	if arg == "" {
		return `""`
	}
	if !strings.ContainsAny(arg, " \t\n\"'\\") {
		return arg
	}
	return fmt.Sprintf("%q", arg)
}

// ANSI escapes from wchisp's colored output would show as junk in the log.
var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

// logSink turns command output into whole lines. A carriage return replaces
// the line being written, so progress bars do not fill the log.
type logSink struct {
	mu    sync.Mutex
	buf   []byte
	lines []string
}

func (s *logSink) Write(p []byte) (int, error) {
	clean := ansiPattern.ReplaceAll(p, nil)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range clean {
		switch b {
		case '\n':
			s.emitLocked()
		case '\r':
			s.buf = s.buf[:0]
		default:
			s.buf = append(s.buf, b)
		}
	}
	return len(p), nil
}

func (s *logSink) emitLocked() {
	line := strings.TrimRight(string(s.buf), " \t")
	s.buf = s.buf[:0]
	if strings.TrimSpace(line) == "" {
		return
	}
	s.lines = append(s.lines, line)
}

// flush emits the last line, which may not end in a newline.
func (s *logSink) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitLocked()
}

func (s *logSink) drain() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.lines) == 0 {
		return nil
	}
	lines := s.lines
	s.lines = nil
	return lines
}
