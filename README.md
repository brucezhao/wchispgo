# WchispGo

因为在 Linux/Mac 下烧录 CH582 系列比较麻烦，所以利用 Go + [MyGo](https://mygo.run) 原生 UI 生成了一个 GUI 工具，用来替代命令行方式烧录 CH58x/CH57x 等 WCH 芯片。

## 功能

- **普通烧录**：选择 `.bin` / `.hex` / `.elf` 固件，执行 `wchisp flash <file>`，可选烧录后是否复位。
- **OTA 出厂烧录**：
  1. 选择固件项目目录（其中包含 `tools/build_ota.py`）；
  2. 点击「编译固件」运行 `python3 tools/build_ota.py`；
  3. 再依次执行：
     - `wchisp flash --no-reset firmware/obj/CollarFactory.hex`
     - `wchisp eeprom write firmware/obj/CollarFactoryData.bin`
     - `wchisp reset`
- **编译并烧录**：一个按钮完成编译和上述三步烧录。
- 实时日志：命令、编译器输出和 wchisp 输出都显示在窗口中，进度刷新信息会合并成一行。
- 可配置 `wchisp` 与 `python3` 的路径（默认从 `PATH` 查找）。

## 环境要求

- Go 1.27.4 或更高版本（`go.mod` 已固定工具链版本，Go 会自动下载）。
- Linux 需要 GTK 3；本项目使用 MyGo 原生 UI，不需要 WebKitGTK。
- 已安装 `wchisp`，并且在 `PATH` 中，或在界面中填写完整路径。
- OTA 编译需要 Python 3，以及 `build_ota.py` 中指定的 WCH RISC-V 工具链。

## 运行

```bash
go tool mygo dev     # 开发模式，热重载
go run .             # 直接运行
go test ./...        # 视图与命令测试
go tool mygo build   # 打包到 build/
```

## 默认项目目录

OTA 模式启动时会尝试使用：

1. 环境变量 `WCHISPGO_PROJECT` 指向的目录；
2. `/home/bruce/Work/Source/MCU/CH582F/collar_ch582`。

该目录必须包含 `tools/build_ota.py`。也可以在界面中点击「选择项目…」重新选择。

## 说明

烧录功能需要连接 WCH 芯片后才能做端到端验证；本仓库中的自动化测试使用假的 `wchisp` 脚本验证命令和顺序，不会操作真实硬件。
