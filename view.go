package main

import (
	"math"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) view(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(20).Gap(14).Children(func() {
		a.header(c, t)
		ui.Divider(c)
		if a.mode == 0 {
			a.normalPanel(c, t)
		} else {
			a.otaPanel(c, t)
		}
		a.logPanel(c, t)
		a.statusBar(c, t)
	})
}

func (a *app) header(c *ui.Context, t *ui.Theme) {
	ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, "WchispGo").FontSize(22).Bold()
			ui.Text(c, "WCH CH58x 图形化烧录工具").FontSize(12).TextColor(t.TextMuted)
		})
		ui.Spacer(c)
		ui.Segmented(c, &a.mode, "普通烧录", "OTA 烧录").
			Label("烧录方式").
			Disabled(a.busy)
	})
}

func (a *app) normalPanel(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, "普通烧录模式").FontSize(16).Bold()
		ui.Text(c, "选择 .bin 或 .hex 固件，执行 wchisp flash。").FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
			ui.TextInput(c, &a.firmwarePath).
				Label("固件文件").
				Placeholder("选择或输入固件路径…").
				Grow(1)
			ui.Button(c, "选择固件…").
				Disabled(a.busy).
				OnClick(a.chooseFirmware)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(16).Children(func() {
			ui.Checkbox(c, &a.resetAfterFlash, "烧录后自动复位").Disabled(a.busy)
			ui.Spacer(c)
			ui.PrimaryButton(c, "开始烧录").
				Disabled(a.busy || strings.TrimSpace(a.firmwarePath) == "").
				OnClick(a.flashNormal)
		})
		a.toolPaths(c, t, false)
	})
}

func (a *app) otaPanel(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, "OTA 出厂烧录模式").FontSize(16).Bold()
		ui.Text(c, "编译 Boot + IAP + App，生成 CollarFactory.hex 与 CollarFactoryData.bin，然后依次烧录并复位。").
			FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
			ui.TextInput(c, &a.projectDir).
				Label("项目目录").
				Placeholder("包含 tools/build_ota.py 的固件项目目录").
				Grow(1)
			ui.Button(c, "选择项目…").
				Disabled(a.busy).
				OnClick(a.chooseProject)
		})
		ui.Column(c).Gap(6).Padding(10).Background(t.Surface).Radius(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "构建产物").Bold()
				ui.Spacer(c)
				ui.Button(c, "刷新").
					Disabled(a.busy).
					OnClick(a.refreshOutputs)
			})
			a.outputLine(c, t, "Factory HEX", a.hexPath, a.hexOK)
			a.outputLine(c, t, "DataFlash", a.dataPath, a.dataOK)
			a.outputLine(c, t, "OTA 包", a.otaPath, a.otaOK)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Button(c, "编译固件").
				Disabled(a.busy || strings.TrimSpace(a.projectDir) == "").
				OnClick(a.buildOnly)
			ui.Button(c, "仅烧录").
				Disabled(a.busy || !a.outputsReady).
				OnClick(a.flashOTA)
			ui.Spacer(c)
			ui.PrimaryButton(c, "编译并烧录").
				Disabled(a.busy || strings.TrimSpace(a.projectDir) == "").
				OnClick(a.buildAndFlash)
		})
		a.toolPaths(c, t, true)
	})
}

func (a *app) outputLine(c *ui.Context, t *ui.Theme, label, path string, ok bool) {
	if path == "" {
		path = "—"
	}
	state, color := "未生成", t.TextMuted
	if ok {
		state, color = "✓ 已生成", t.Success
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, label).Width(88).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, path).Font("monospace").FontSize(12).SingleLine().Grow(1)
		ui.Text(c, state).FontSize(11).TextColor(color)
	})
}

// toolPaths lets the user point the app at wchisp and, on the OTA page, at
// Python when they are not on PATH.
func (a *app) toolPaths(c *ui.Context, t *ui.Theme, withPython bool) {
	ui.Row(c).AlignItems(ui.End).Gap(12).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "wchisp 路径").FontSize(11).TextColor(t.TextMuted)
			ui.TextInput(c, &a.wchispPath).Label("wchisp 路径").Width(230)
		})
		if withPython {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "Python 路径").FontSize(11).TextColor(t.TextMuted)
				ui.TextInput(c, &a.pythonPath).Label("Python 路径").Width(200)
			})
		}
		ui.Spacer(c)
	})
}

func (a *app) logPanel(c *ui.Context, t *ui.Theme) {
	// Follow the end of the log unless the user scrolled up.
	if a.logScroll.Y >= a.logScroll.MaxY {
		a.logScroll.Y = math.MaxFloat32
	}

	ui.Column(c).Grow(1).Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "运行日志").Bold()
			if a.busy {
				ui.Spinner(c).Size(16, 16).Label("正在执行")
			}
			ui.Spacer(c)
			ui.Button(c, "清空").
				Disabled(a.busy || len(a.logLines) == 0).
				OnClick(a.clearLog)
			ui.Button(c, "打开输出目录").
				Disabled(a.projectDir == "").
				OnClick(a.openOutputDir)
		})
		text := strings.Join(a.logLines, "\n")
		if text == "" {
			text = "等待操作…"
		}
		ui.ScrollBoth(c).
			TrackScroll(&a.logScroll).
			Grow(1).
			Padding(10).
			Background(t.Surface).
			Radius(8).
			Border(1, t.Border).
			Children(func() {
				ui.Text(c, text).
					Font("monospace").
					FontSize(12).
					LineHeight(1.45).
					NoWrap().
					Selectable()
			})
	})
}

func (a *app) statusBar(c *ui.Context, t *ui.Theme) {
	color := t.TextMuted
	switch {
	case a.statusErr:
		color = t.Danger
	case !a.busy && strings.HasPrefix(a.status, "完成"):
		color = t.Success
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		if a.busy {
			ui.Spinner(c).Size(14, 14).Label("正在执行")
		}
		ui.Text(c, a.status).FontSize(12).TextColor(color).SingleLine()
	})
}

func (a *app) appendLog(lines []string) {
	if len(lines) == 0 {
		return
	}
	a.logLines = append(a.logLines, lines...)
	const maxLines = 2000
	if len(a.logLines) > maxLines {
		a.logLines = append([]string(nil), a.logLines[len(a.logLines)-maxLines:]...)
	}
}

func (a *app) clearLog() {
	a.logLines = nil
	a.logScroll.Y = 0
}

func (a *app) openOutputDir() {
	if strings.TrimSpace(a.projectDir) == "" {
		return
	}
	dir := filepath.Join(strings.TrimSpace(a.projectDir), "firmware", "obj")
	if err := mygo.Shell.OpenPath(dir); err != nil {
		a.status = "无法打开目录：" + err.Error()
		a.statusErr = true
	}
}
