# 双弦 · StickType

用 DualSense 的两个摇杆输入拼音、用右摇杆移动鼠标，随时切回游戏手柄。适用于 Windows 11 x64。程序通过 Windows Raw Input 读取手柄，通过 SendInput 向前台窗口发送键鼠输入，使用系统自带的 HID 驱动。

[下载 Windows x64 免安装版](https://github.com/CyberLegendX/StickType/releases/latest/download/StickType-win11-x64.exe) · [版本与 SHA-256 校验文件](https://github.com/CyberLegendX/StickType/releases)

[查看更新日志](CHANGELOG.md) · [v0.2.0 发布说明](https://github.com/CyberLegendX/StickType/releases/tag/v0.2.0)

## 开始使用

1. 用 USB 数据线或蓝牙连接标准版 DualSense。当前识别的设备 ID 为 `054C:0CE6`。如果旧版正在运行，请先退出旧版。
2. 双击 EXE，将光标放进输入框，切换到你常用的中文拼音输入法。
3. 轻推摇杆，查看浮层高亮的字母。沿选定方向推到阈值即可输入，松开回中再输下一个字母。按 × 将当前首选词送入文本框。
4. 单按 **Options** 切换打字与鼠标。同时按 **Create + Options** 切入纯手柄模式，再按一次回到刚才的映射模式。

## 在手柄图上改键

在「按键映射」右上角选择打字或鼠标模式。单键直接点选，组合键依次点两个位置。右侧按编辑、输入、鼠标、系统和导航分类，选中后点击「保存并应用」。例如，把 R1 + × 设为粘贴时，选择「组合键」，点 R1 和 ×，再选「编辑」中的「粘贴」。

![双弦按键映射窗口，左侧手柄图选中 R1，右侧选择编辑分类的复制动作](docs/mapping.png)

「手势」页也能用同一组功能按钮。打开「显示设置」可分别调整主窗口和字母浮层的大小、不透明度。预览只显示浮层，保存后所有窗口应用新设置。

## 鼠标异常时

按 **Ctrl + Alt + F11** 暂停键鼠输出，或用 **Create + Options** 切回纯手柄模式。若系统占用了紧急停止键，主窗口会提示。需要恢复映射时请先松开按键、让摇杆回中。

诊断日志位于 `%LOCALAPPDATA%\StickType\diagnostics.log`。它记录模式切换、设备状态和异常暂停，不记录打字内容、剪贴板或窗口标题。日志仅在本机轮换保存。

## 功能及特性表

| 功能 | 默认操作与效果 | 可调整内容 |
|---|---|---|
| 双摇杆打字 | 每个摇杆有 8 个方向。主层放 16 个常用字母，按住 L1 使用扩展层，两层覆盖全部 26 个字母 | 四个字母圈的字符与顺序、层切换键、出字阈值 45–98%（默认 75%） |
| 字母预览 | 浮层显示两个字母圈和当前方向，保留文本框焦点。摇杆回中后才能再次出字 | 浮层大小 80–220%，不透明度 20–100%，支持预览 |
| 中文输入 | 字母送给前台输入法组词。× 发送空格，○ 退格，△ 回车，□ 取消。R1 加 ←、↑、→、↓ 分别发送候选序号 2–5 | 选词、翻页和编辑键可按输入法习惯重绑 |
| 鼠标 | 右摇杆轻推微调、推远加速。R2 左键（可按住拖动），L2 右键，方向键上下滚动 | 指针速度参数 100–4000（默认 1100）、鼠标键与滚轮映射 |
| 系统与编辑快捷键 | 单键切输入法、复制、全屏截图；双键组合粘贴、撤销、切换窗口 | 打字与鼠标各有独立映射表，支持自定义键盘组合 |
| 图形化改键 | 在手柄图上点选单键、双键组合，也可以选择手势 | 五类动作和自定义快捷键 |
| 鼠标保护 | 断流超过 250 毫秒后释放拖动，异常输入过密时暂停映射 | Ctrl + Alt + F11 紧急停止 |
| 纯手柄模式 | Create + Options 暂停键鼠映射，游戏继续接收原生 DualSense 输入。返回时等摇杆回中，避免误动 | 可重绑「切换纯手柄」，也能在主窗口切换 |
| 触控手势 | 单指轻点、长触、双指轻点和四向滑动，共 7 种。抬手触发，按下触控板实体键会取消该次手势 | 各模式下单独指定动作或停用，轻点容差 1–10%、滑动距离 5–60%、长触 180–1500 毫秒 |
| 振动反馈 | 摇杆出字、模式切换、手势和按键动作有独立配置。默认出字振一次，模式切换振两次，按键动作静默 | 左右强度各 0–100%，每次 15–500 毫秒，连续 1–3 次，支持试振 |
| 本地配置 | 窗口大小 80–160%，不透明度 50–100%。旧配置升级时保留已有绑定 | 设置保存在 `%LOCALAPPDATA%\StickType\settings.json`，可复制备份 |

## 默认快捷键

| 手柄按法 | Windows 输入 | 用途 |
|---|---|---|
| Create | `Win + Space` | 切换输入法 |
| 轻按并松开 R1，或 R1 + □ | `Ctrl + C` | 复制 |
| R1 + × / ○ / △ | `Ctrl + V` / `Ctrl + Z` / `Ctrl + A` | 粘贴 / 撤销 / 全选 |
| 按下触控板实体键 | `Win + PrintScreen` | 全屏截图 |
| Create + △ | `Win + Shift + S` | 选区截图 |
| Create + × | `Alt + Tab` | 切换窗口 |

同时承担组合键功能的单键会在松开时执行。按住 R1 再按 × 会触发一次粘贴，松开 R1 时不会跟着复制。已有自定义配置的实际按法请看主窗口提示。

## 默认触控板手势

| 手势 | 打字模式 | 鼠标模式 |
|---|---|---|
| 单指轻点 | 空格 / 确认首选词 | 左键 |
| 单指长触 | 退格 | 右键 |
| 双指轻点 | 切换打字 / 鼠标模式 | 中键 |
| 左滑 / 右滑 | 发送减号 / 等号，用于支持这组按键的输入法翻页 | 浏览器后退 / 前进 |
| 上滑 / 下滑 | 上 / 下方向键 | 向上 / 向下滚动 |

## 从源码构建

项目使用 Go 标准库。安装 Go 1.24 或更高版本，在仓库根目录执行。首发 EXE 使用 Go 1.24.5 构建。

**Windows x64 · PowerShell**

```powershell
go test ./...
go build -trimpath -buildvcs=false -ldflags="-s -w -H windowsgui" -o StickType-win11-x64.exe ./cmd/sticktype
```

**Linux / macOS · 交叉编译 Windows x64**

```sh
go test ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags="-s -w -H windowsgui" -o StickType-win11-x64.exe ./cmd/sticktype
```

## 源码与测试

| 路径 | 职责 |
|---|---|
| `cmd/sticktype/core.go` | 解析手柄输入报告、摇杆扇区与阈值、组合键判定、默认映射及配置升级 |
| `cmd/sticktype/app_windows.go`、`win_windows.go` | 窗口消息循环、设备连接、模式切换、按键和指针输出 |
| `cmd/sticktype/ui_windows.go`、`touchui_windows.go`、`mapping_windows.go`、`display_windows.go` | 主窗口、字母预览、按键与触控设置界面 |
| `cmd/sticktype/touch.go`、`motors.go`、`hid_windows.go` | 触点追踪、手势识别、振动时序和 USB / 蓝牙 HID 输出 |
| `cmd/sticktype/stream.go`、`diagnostics_windows.go` | 鼠标报告合并、输入频率保护及本地诊断 |
| `cmd/sticktype/*_test.go` | 报告解码、快捷键、配置迁移、手势与振动测试，以及可选的 Windows 桌面集成测试 |

`go test ./...` 运行普通测试。桌面集成测试需在独立的 Windows 测试桌面或 Wine 环境中运行，会移动指针、操作剪贴板、修改测试账号的映射设置，并关闭测试用程序。先启动刚构建的 EXE、保持默认打字模式，再执行下面的命令。

```sh
go test -tags integration -count=1 ./cmd/sticktype
```

发布验证使用模拟手柄报告和 Wine，覆盖窗口启动、拼音字母送入文本框、快捷键送达、鼠标拖动释放、模式往返、手势与振动报文。实体 DualSense 的无线连接、实际振感、Windows 11 中文候选窗与游戏联动仍待实机验证。

## 许可

项目源码采用 [MIT 许可证](LICENSE)。发布的 EXE 包含 Go 运行时，随附 [Go 许可证](licenses/Go-LICENSE.txt)。
