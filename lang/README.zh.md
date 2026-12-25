# Robotgo

<p align="center">
  <img src="../docs/robotgo-logo.svg" width="560" alt="RobotGo 标志 — 带鼠标指针的机器人" />
</p>

[![Build Status](https://github.com/go-vgo/robotgo/workflows/Go/badge.svg)](https://github.com/go-vgo/robotgo/commits/master)
[![CircleCI Status](https://circleci.com/gh/go-vgo/robotgo.svg?style=shield)](https://circleci.com/gh/go-vgo/robotgo)
[![codecov](https://codecov.io/gh/go-vgo/robotgo/branch/master/graph/badge.svg)](https://codecov.io/gh/go-vgo/robotgo)
[![golangci-lint](https://github.com/go-vgo/robotgo/actions/workflows/lint.yml/badge.svg)](https://github.com/go-vgo/robotgo/actions/workflows/lint.yml)
[![GoDoc](https://pkg.go.dev/badge/github.com/go-vgo/robotgo?status.svg)](https://pkg.go.dev/github.com/go-vgo/robotgo?tab=doc)
[![GitHub release](https://img.shields.io/github/release/go-vgo/robotgo.svg)](https://github.com/go-vgo/robotgo/releases/latest)
<a href="https://discord.gg/npPb3NzE4A"><img src="https://img.shields.io/discord/1484658282777018551.svg?logo=discord&logoColor=white&label=Discord&color=5865F2" alt="Join the Discord chat at https://discord.gg/npPb3NzE4A"></a>

[English](../README.md) | 简体中文 | [繁體中文](README.zht.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | [Français](README.fr.md) | [Deutsch](README.de.md) | [Español](README.es.md) | [Русский](README.ru.md) | [Português](README.pt.md)

> Golang 桌面自动化、自动测试以及 AI 计算机操作（Computer Use）。<br>
> 控制鼠标、键盘，读取屏幕，进程、窗口句柄、图像与位图，以及全局事件监听。

RobotGo 支持 Mac、Windows 和 Linux；并且支持 arm64 与 x86-amd64 架构。

我正在打造 [Codg](https://github.com/vcaesar/codg)，一个简单易用的 AI 智能体（Agent）工作系统：自动化、异步、并发、高效且高准确度。

<p align="center">
<a href="https://github.com/vcaesar/codg" rel="nofollow">
<img width="800" alt="Codg Demo" src="https://github.com/vcaesar/codg/raw/main/demo/26-04-1.png" />
</a>
</p>

[RobotGo-Pro](https://github.com/vcaesar/robotgo-pro) 提供 JavaScript、Python、Lua 等其他语言版本、技术支持、新功能以及最新的 robotgo 版本（“目前无开源版本”）。

## 目录

- [文档](#docs)
- [捐赠](#donate)
- [绑定](#binding)
- [环境要求](#requirements)
- [无 Cgo 构建](#cgo-free-builds)
- [安装](#installation)
- [更新](#update)
- [示例](#examples)
- [类型转换与按键](https://github.com/go-vgo/robotgo/blob/master/docs/keys.md)
- [交叉编译](https://github.com/go-vgo/robotgo/blob/master/docs/install.md#crosscompiling)
- [Computer Use MCP](#computer-use-mcp)
- [作者](#authors)
- [计划](#plans)
- [许可证](#license)

## Docs

- [GoDoc](https://godoc.org/github.com/go-vgo/robotgo) <br>
- [API 文档](https://github.com/go-vgo/robotgo/blob/master/docs/doc.md)（已弃用，不再更新）

## Donate

捐赠者、赞助商或其他事宜，请联系：vzvway@gmail.com

## Binding

[ADB](https://github.com/vcaesar/adb)，封装了 Android adb 和 iOS WDA，提供与 robotgo 兼容的 API。

## Requirements

**Go 1.26+**（见 [go.mod](../go.mod)）以及一个后端：

- **默认（Cgo）：** `CGO_ENABLED=1`、一个 C 编译器，以及下列平台库。
- **纯 Go（实验性）：** 无需 C 工具链；见[无 Cgo 构建](#cgo-free-builds)。

两者都需要为你所用功能安装对应的[功能相关依赖](#feature-specific-dependencies)。

### Default Cgo setup

#### macOS

Go 和 Xcode 命令行工具（Clang）：

```sh
brew install go
xcode-select --install
```

**权限（Cgo 与纯 Go）：** 在 **系统设置 > 隐私与安全性** 中，为应用或终端授予
**辅助功能**（输入）和 **屏幕录制**（捕获）权限。

#### Windows

```powershell
winget install GoLang.Go
```

此外还需 **一个** C 工具链。[LLVM-MinGW](https://github.com/mstorsjo/llvm-mingw)：

```powershell
winget install MartinStorsjo.LLVM-MinGW.UCRT
$env:CC = "clang"
```

或 [MinGW-w64 (WinLibs)](https://winlibs.com/)：

```powershell
winget install BrechtSanders.WinLibs.POSIX.UCRT
$env:CC = "gcc"
```

工具链的 `bin` 目录（例如 `C:\mingw64\bin`）必须位于 `PATH` 中且与 `GOARCH`
匹配。其他任何兼容 Cgo 的编译器同样可用，例如手动安装的
[MinGW-w64](https://sourceforge.net/projects/mingw-w64/files)。

[Bitmap](https://github.com/vcaesar/bitmap) 仅为 MinGW-w64 附带 libpng；
使用其他工具链时，需自行构建 libpng。

#### Linux (X11)

构建：GCC、libc 头文件、X11/XTest 头文件。运行：带 XTEST 的 X 服务器并设置
`DISPLAY`。原生 Wayland 请见[无 Cgo 构建](#cgo-free-builds)。

**Ubuntu / Debian：**

```sh
# Go（发行版自带的包过旧时用 Snap）
sudo snap install go --classic
# 或：sudo apt install golang

# 核心（Cgo）：编译器、libc、X11、XTest
sudo apt install gcc libc6-dev libx11-dev xorg-dev libxtst-dev

# 剪贴板（X11）
sudo apt install xsel xclip

# Bitmap：libpng
sudo apt install libpng++-dev

# GoHook：XCB、XKB
sudo apt install xcb libxcb-xkb-dev x11-xkb-utils libx11-xcb-dev libxkbcommon-x11-dev libxkbcommon-dev
```

**Fedora：**

```sh
# 核心（Cgo）：编译器、libc、X11、XTest
sudo dnf install gcc glibc-devel libX11-devel libXtst-devel

# 剪贴板（X11）
sudo dnf install xsel xclip

# Bitmap：libpng
sudo dnf install libpng-devel

# GoHook：XKB（Fedora < 34：用 xorg-x11-xkb-utils-devel 代替 xkbcomp-devel）
sudo dnf install libxkbcommon-devel libxkbcommon-x11-devel xkbcomp-devel
```

### Feature-specific dependencies

在核心环境之上，仅在使用相应功能时才需要：

- **Linux 剪贴板（Cgo 与纯 Go）：** X11 上需 `xclip` 或 `xsel`；
  Wayland 上需 `wl-clipboard`：

  ```sh
  sudo apt install wl-clipboard   # Ubuntu / Debian
  sudo dnf install wl-clipboard   # Fedora
  ```

- **[Bitmap](https://github.com/vcaesar/bitmap)：** libpng 头文件。
- **[GoHook](https://github.com/robotn/gohook)：** Linux 上的 XCB/XKB 头文件。

Bitmap 和 GoHook 是独立的 Cgo 包；纯 Go 的 RobotGo 后端并不会消除它们对 C 的
依赖。

## Cgo-free Builds

**实验性的纯 Go 后端**可在 `CGO_ENABLED=0` 下构建与交叉编译（无需 GCC、MinGW、
Xcode 或 X11 头文件）。导入路径和 API 不变；后端由**构建标签**选择 ——
仅设置 `CGO_ENABLED=0` 不会选择任何后端。

| 目标 `GOOS`   | 构建标签  | 包                     | 运行时要求                                                       |
| ------------- | --------- | ---------------------- | ---------------------------------------------------------------- |
| `windows`     | `win`     | [win](../win/)         | 仅需 Win32，无额外运行时                                         |
| `darwin`      | `mac`     | [darwin](../darwin/)   | 系统框架与[隐私权限](#macos)                                     |
| `linux`       | `x11`     | [x11](../x11/)         | 带 XTEST 的 X 服务器，已设置 `DISPLAY`                           |
| `linux`       | `wayland` | [wayland](../wayland/) | wlroots 合成器，见 [Wayland](#wayland)                           |
| `linux`       | `libei`   | [libei](../libei/)     | RemoteDesktop portal（GNOME/KDE），见 [libei](#libei-gnome--kde) |

**`purego`** 是一个快捷方式：macOS 上为 `mac`，Windows 上为 `win`，Linux 上为
`wayland`。在 Linux 上可追加 `x11` 或 `libei` 来覆盖（`-tags "purego,x11"`）。

只使用**一个**与 `GOOS` 匹配的后端标签；诸如 `x11,libei` 的组合无法编译
（`purego` 加一个 Linux 覆盖标签是唯一例外）。

### Build commands

```sh
# 当前操作系统
CGO_ENABLED=0 go build -tags purego .

# 交叉编译
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags win .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -tags mac .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -tags x11 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -tags wayland .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -tags libei .
```

PowerShell：`$env:CGO_ENABLED = "0"; go build -tags purego .`

请构建模块根目录（`.`）或你自己的包，而不是 `./...`：`examples/` 和部分子包需要
仅 Cgo 可用的 API。

### Limitations

上述运行时要求依然适用。仅 Cgo 可用的 API，如 `CaptureScreen` / `FreeBitmap`，
并不存在；请使用 `CaptureImg`。不支持的操作返回 `ErrNotSupported`（或空结果）。

- **`mac`：** 无窗口管理 —— `ActiveName` 返回 `ErrNotSupported`，
  `GetTitle` 返回 `""`，最小化/最大化/关闭为空操作。
- **`wayland`、`libei`：** `Location()` 返回 RobotGo 最后注入的位置，而非物理
  光标位置。剪贴板需要 `wl-clipboard`。

#### Wayland

需要一个 wlroots 合成器（Sway、Hyprland、Wayfire 等），已设置 `WAYLAND_DISPLAY`
和 `XDG_RUNTIME_DIR`，并暴露：

| 功能     | 协议全局对象                       |
| -------- | ---------------------------------- |
| 鼠标控制 | `zwlr_virtual_pointer_manager_v1`  |
| 键盘控制 | `zwp_virtual_keyboard_manager_v1`  |
| 屏幕捕获 | `zwlr_screencopy_manager_v1`       |
| 窗口管理 | `zwlr_foreign_toplevel_manager_v1` |

GNOME 和 KDE 不提供这些协议；请在其上使用 `libei`。

#### libei (GNOME / KDE)

输入通过 `xdg-desktop-portal` 的 **RemoteDesktop** D-Bus 接口完成：需要会话总线、
`xdg-desktop-portal` 以及一个实现该接口的后端（`xdg-desktop-portal-gnome`、
`-kde` 或 `-wlr`）。首次运行会显示授权对话框；恢复令牌缓存在
`$XDG_STATE_HOME/robotgo` 下。

绝对移动使用关联的 ScreenCast 流（默认）；设置 `libei.LinkScreenCast = false`
则仅使用相对移动。屏幕捕获和窗口管理返回 `ErrNotSupported`。

## Installation

```sh
go get github.com/go-vgo/robotgo
```

```go
import "github.com/go-vgo/robotgo"
```

使用 Bitmap 时出现 `png.h: No such file or directory`：请查看其 libpng 要求以及
[issues/47](https://github.com/go-vgo/robotgo/issues/47)。

## Update

```sh
go get -u github.com/go-vgo/robotgo
```

注意 go1.10.x 的 C 文件编译缓存问题，[golang #24355](https://github.com/golang/go/issues/24355)。
`go mod vendor` 问题，[golang #26366](https://github.com/golang/go/issues/26366)。

## [Examples](https://github.com/go-vgo/robotgo/blob/master/examples)

#### [鼠标](https://github.com/go-vgo/robotgo/blob/master/examples/mouse/main.go)

```Go
package main

import (
  "errors"
  "fmt"

  "github.com/go-vgo/robotgo"
)

func main() {
  robotgo.MouseSleep = 300

  robotgo.Move(100, 100)
  fmt.Println(robotgo.Location())
  robotgo.Move(100, -200) // multi screen supported
  robotgo.MoveSmooth(120, -150)
  fmt.Println(robotgo.Location())

  robotgo.ScrollDir(10, "up")
  robotgo.ScrollDir(20, "right")

  robotgo.Scroll(0, -10)
  robotgo.Scroll(100, 0)

  robotgo.MilliSleep(100)
  robotgo.ScrollSmooth(-10, 6)
  // robotgo.ScrollRelative(10, -100)

  robotgo.Move(10, 20)
  robotgo.MoveRelative(0, -10)
  robotgo.DragSmooth(10, 10)

  robotgo.Click("wheelRight")
  robotgo.Click("left", true)
  robotgo.MoveSmooth(100, 200, 1.0, 10.0)

  robotgo.Toggle("left")
  robotgo.Toggle("left", "up")

  // 检查返回的错误, 无效参数会返回错误
  if err := robotgo.ScrollDir(10, "forward"); err != nil {
    fmt.Println("robotgo.ScrollDir error:", err)
  }

  // 不同后端行为不同: Cgo 返回错误, 纯 Go 执行一次左键单击并返回 nil
  if err := robotgo.Click("left", "double"); err != nil {
    fmt.Println("robotgo.Click error:", err)
  }

  // MoveSmoothRelative 将平滑移动失败报告为 ErrSmoothMove
  err := robotgo.MoveSmoothRelative(10, -10)
  if errors.Is(err, robotgo.ErrSmoothMove) {
    fmt.Println("smooth move failed:", err)
  }

  // 纯 Go 后端对不支持的操作返回 ErrNotSupported
  err = robotgo.Move(100, 200)
  if errors.Is(err, robotgo.ErrNotSupported) {
    fmt.Println("robotgo.Move is not supported by this backend")
  }
}
```

#### [键盘](https://github.com/go-vgo/robotgo/blob/master/examples/key/main.go)

```Go
package main

import (
  "errors"
  "fmt"

  "github.com/go-vgo/robotgo"
)

func main() {
  robotgo.Type("Hello World")
  robotgo.Type("だんしゃり", 0, 1)
  // robotgo.Type("テストする")

  robotgo.Type("Hi, Seattle space needle, Golden gate bridge, One world trade center.")
  robotgo.Type("Hi galaxy, hi stars, hi MT.Rainier, hi sea. こんにちは世界.")
  robotgo.Sleep(1)

  // ustr := uint32(robotgo.CharCodeAt("Test", 0))
  // robotgo.UnicodeType(ustr)

  robotgo.KeySleep = 100
  robotgo.KeyTap("enter")
  // robotgo.Type("en")
  robotgo.KeyTap("i", "alt", "cmd")

  arr := []string{"alt", "cmd"}
  robotgo.KeyTap("i", arr)

  robotgo.MilliSleep(100)
  robotgo.KeyToggle("a")
  robotgo.KeyToggle("a", "up")

  robotgo.WriteAll("Test")
  text, err := robotgo.ReadAll()
  if err == nil {
    fmt.Println(text)
  }

  // 未知的按键名会返回错误, 而不是按下错误的按键
  if err := robotgo.KeyTap("notakey"); err != nil {
    fmt.Println("robotgo.KeyTap error:", err)
  }

  // TypeStr 返回第一个输入错误, Type 只返回已输入的字符数
  if err := robotgo.TypeStr("Hello, 世界"); err != nil {
    fmt.Println("robotgo.TypeStr error:", err)
  }

  // 按住修饰键, 然后始终释放它并检查两个错误
  if err := robotgo.KeyDown("shift"); err == nil {
    err = errors.Join(robotgo.KeyTap("a"), robotgo.KeyUp("shift"))
    if err != nil {
      fmt.Println("shift + a error:", err)
    }
  }
}
```

#### [屏幕](https://github.com/go-vgo/robotgo/blob/master/examples/screen/main.go)

```Go
package main

import (
  "fmt"
  "strconv"

  "github.com/go-vgo/robotgo"
  "github.com/vcaesar/imgo"
)

func main() {
  x, y := robotgo.Location()
  fmt.Println("pos: ", x, y)

  color := robotgo.GetPixelColor(100, 200)
  fmt.Println("color---- ", color)

  sx, sy := robotgo.GetScreenSize()
  fmt.Println("get screen size: ", sx, sy)

  bit := robotgo.CaptureScreen(10, 10, 30, 30)
  defer robotgo.FreeBitmap(bit)

  img := robotgo.ToImage(bit)
  imgo.Save("test.png", img)

  num := robotgo.DisplaysNum()
  for i := 0; i < num; i++ {
    robotgo.DisplayID = i
    img1, _ := robotgo.CaptureImg()
    path1 := "save_" + strconv.Itoa(i)
    robotgo.Save(img1, path1+".png")
    robotgo.SaveJpeg(img1, path1+".jpeg", 50)

    img2, _ := robotgo.CaptureImg(10, 10, 20, 20)
    robotgo.Save(img2, "test_"+strconv.Itoa(i)+".png")

    x, y, w, h := robotgo.GetDisplayBounds(i)
    img3, err := robotgo.CaptureImg(x, y, w, h)
    fmt.Println("Capture error: ", err)
    robotgo.Save(img3, path1+"_1.png")
  }
}
```

#### [位图](https://github.com/vcaesar/bitmap/blob/main/examples/main.go)

```Go
package main

import (
  "fmt"

  "github.com/go-vgo/robotgo"
  "github.com/vcaesar/bitmap"
)

func main() {
  bit := robotgo.CaptureScreen(10, 20, 30, 40)
  // use `defer robotgo.FreeBitmap(bit)` to free the bitmap
  defer robotgo.FreeBitmap(bit)

  fmt.Println("bitmap...", bit)
  img := robotgo.ToImage(bit)
  // robotgo.SavePng(img, "test_1.png")
  robotgo.Save(img, "test_1.png")

  bit2 := robotgo.ToCBitmap(robotgo.ImgToBitmap(img))
  fx, fy := bitmap.Find(bit2)
  fmt.Println("FindBitmap------ ", fx, fy)
  robotgo.Move(fx, fy)

  arr := bitmap.FindAll(bit2)
  fmt.Println("Find all bitmap: ", arr)

  fx, fy = bitmap.Find(bit)
  fmt.Println("FindBitmap------ ", fx, fy)

  bitmap.Save(bit, "test.png")
}
```

#### [OpenCV](https://github.com/vcaesar/gcv)

```Go
package main

import (
  "fmt"
  "math/rand"

  "github.com/go-vgo/robotgo"
  "github.com/vcaesar/gcv"
  "github.com/vcaesar/bitmap"
)

func main() {
  opencv()
}

func opencv() {
  name := "test.png"
  name1 := "test_001.png"
  robotgo.SaveCapture(name1, 10, 10, 30, 30)
  robotgo.SaveCapture(name)

  fmt.Print("gcv find image: ")
  fmt.Println(gcv.FindImgFile(name1, name))
  fmt.Println(gcv.FindAllImgFile(name1, name))

  bit := bitmap.Open(name1)
  defer robotgo.FreeBitmap(bit)
  fmt.Print("find bitmap: ")
  fmt.Println(bitmap.Find(bit))

  // bit0 := robotgo.CaptureScreen()
  // img := robotgo.ToImage(bit0)
  // bit1 := robotgo.CaptureScreen(10, 10, 30, 30)
  // img1 := robotgo.ToImage(bit1)
  // defer robotgo.FreeBitmapArr(bit0, bit1)
  img, _ := robotgo.CaptureImg()
  img1, _ := robotgo.CaptureImg(10, 10, 30, 30)

  fmt.Print("gcv find image: ")
  fmt.Println(gcv.FindImg(img1, img))
  fmt.Println()

  res := gcv.FindAllImg(img1, img)
  fmt.Println(res[0].TopLeft.Y, res[0].Rects.TopLeft.X, res)
  x, y := res[0].TopLeft.X, res[0].TopLeft.Y
  robotgo.Move(x, y-rand.Intn(5))
  robotgo.MilliSleep(100)
  robotgo.Click()

  res = gcv.FindAll(img1, img) // use find template and sift
  fmt.Println("find all: ", res)
  res1 := gcv.Find(img1, img)
  fmt.Println("find: ", res1)

  img2, _, _ := robotgo.DecodeImg("test_001.png")
  x, y = gcv.FindX(img2, img)
  fmt.Println(x, y)
}
```

#### [事件](https://github.com/robotn/gohook/blob/master/examples/main.go)

```Go
package main

import (
  "fmt"

  // "github.com/go-vgo/robotgo"
  hook "github.com/robotn/gohook"
)

func main() {
  add()
  low()
  event()
}

func add() {
  fmt.Println("--- Please press ctrl + shift + q to stop hook ---")
  hook.Register(hook.KeyDown, []string{"q", "ctrl", "shift"}, func(e hook.Event) {
    fmt.Println("ctrl-shift-q")
    hook.End()
  })

  fmt.Println("--- Please press w---")
  hook.Register(hook.KeyDown, []string{"w"}, func(e hook.Event) {
    fmt.Println("w")
  })

  s := hook.Start()
  <-hook.Process(s)
}

func low() {
	evChan := hook.Start()
	defer hook.End()

	for ev := range evChan {
		fmt.Println("hook: ", ev)
	}
}

func event() {
  ok := hook.AddEvents("q", "ctrl", "shift")
  if ok {
    fmt.Println("add events...")
  }

  keve := hook.AddEvent("k")
  if keve {
    fmt.Println("you press... ", "k")
  }

  mleft := hook.AddEvent("mleft")
  if mleft {
    fmt.Println("you press... ", "mouse left button")
  }
}
```

#### [窗口](https://github.com/go-vgo/robotgo/blob/master/examples/window/main.go)

```Go
package main

import (
  "fmt"

  "github.com/go-vgo/robotgo"
)

func main() {
  fpid, err := robotgo.FindIds("Google")
  if err == nil {
    fmt.Println("pids... ", fpid)

    if len(fpid) > 0 {
      robotgo.Type("Hi galaxy!", fpid[0])
      robotgo.KeyTap("a", fpid[0], "cmd")

      robotgo.KeyToggle("a", fpid[0])
      robotgo.KeyToggle("a", fpid[0], "up")

      robotgo.ActivePid(fpid[0])

      robotgo.Kill(fpid[0])
    }
  }

  robotgo.ActiveName("chrome")

  isExist, err := robotgo.PidExists(100)
  if err == nil && isExist {
    fmt.Println("pid exists is", isExist)

    robotgo.Kill(100)
  }

  abool := robotgo.Alert("test", "robotgo")
  if abool {
 	  fmt.Println("ok@@@ ", "ok")
  }

  title := robotgo.GetTitle()
  fmt.Println("title@@@ ", title)
}
```

## Computer Use MCP

`robotgo-mcp` 默认通过 stdio 暴露 RobotGo 的 17 个计算机操作 MCP 工具。下文介绍可选的 HTTP 远程访问模式。使用纯 Go 后端构建。Linux 使用 X11 时，设置 `CGO_ENABLED=0` 并使用 `-tags "purego,x11"`：

```sh
mkdir -p ~/bin
CGO_ENABLED=0 go build -tags purego -o ~/bin/robotgo-mcp ./cmd/robotgo-mcp
claude mcp add robotgo-dry -- ~/bin/robotgo-mcp --dry-run
claude mcp add robotgo -- ~/bin/robotgo-mcp --max-long-edge 1920
stop_file="${ROBOTGO_MCP_STOP:-${XDG_STATE_HOME:-$HOME/.local/state}/robotgo-mcp/STOP}"
mkdir -p "$(dirname "$stop_file")"
touch "$stop_file"  # 紧急停止；删除该文件即可恢复
```

`--dry-run` 仍会执行启动自检、截图和光标读取，但不会注入鼠标或键盘输入；动作仍会写入审计日志。默认日志路径为 `$XDG_STATE_HOME/robotgo-mcp/actions.jsonl`；未设置 `XDG_STATE_HOME` 时使用 `~/.local/state/robotgo-mcp/actions.jsonl`。Windows 使用用户配置目录下的 `robotgo-mcp/actions.jsonl`。默认停止文件为同一目录中的 `STOP`。

可用 `--stop-file PATH`、`--audit-log PATH` 覆盖路径，或设置 `ROBOTGO_MCP_STOP`、`ROBOTGO_MCP_AUDIT` 环境变量；命令行参数优先于环境变量。审计记录以追加方式写入；`type` 工具的文本内容不会写入审计日志。支持 Unix 权限的系统上，审计目录权限为 `0700`，日志文件权限为 `0600`。

### 批量动作

`robotgo-mcp` 的 `batch` 工具可以在一个回合内按顺序执行已知的一串动作。限制与英文版相同：最多 20 个动作，`wait` 合计最多 30 秒，`screenshot` 和 `zoom` 只能放在最后。

填表分两批：第一批填完全部字段，并以截图核对收尾；第二批提交，并以截图收尾。不要把填写和提交放在同一批里，因为提交前的核对不能省。确认框只有在本任务里已经见过之后，才能和提交放在同一批里点击。

第一批，填写并核对：

```json
{
  "actions_json": "[{\"action\":\"left_click\",\"coordinate\":[500,180]},{\"action\":\"type\",\"text\":\"Desk\"},{\"action\":\"left_click\",\"coordinate\":[500,260]},{\"action\":\"type\",\"text\":\"12\"},{\"action\":\"screenshot\"}]"
}
```

第二批，核对截图后提交：

```json
{
  "actions_json": "[{\"action\":\"left_click\",\"coordinate\":[640,420]},{\"action\":\"wait\",\"duration\":2},{\"action\":\"screenshot\"}]"
}
```

#### 表格单元格

两个只在 batch 中使用的动作，录入表格时不必依赖上一批结束时留下的光标位置：

- `goto_cell`：参数 `cell` 为 A1 形式地址（如 `H2`、`AZ200`；接受小写和 `$H$2` 并规范化；列 A–AZ、行 1–200）。只用键盘定位：`Esc`、`Ctrl+Home`，再按目标列之前的列数按右方向键、按目标行之前的行数按下方向键。按键发送到前台窗口，使用前先确认前台是表格；工作表有冻结窗格（`Ctrl+Home` 停在冻结区右下的第一格）、有隐藏行或隐藏列（方向键会跳过隐藏格）时不保证定位正确；Scroll Lock 打开时方向键只滚动工作表，不移动选区。
- `paste_block`：参数 `text`（最多 65536 字节），不看长度，总是通过剪贴板粘贴，然后恢复原剪贴板文本。Tab 分列、换行分行。写入剪贴板后会先回读核对，再发送 Ctrl+V：如果剪贴板读不到文本、是非文本数据（如图片），或内容与 `text` 不再逐字相同（例如被别的程序占用），就返回错误，不发送粘贴键、不恢复剪贴板，也不退回逐键输入；报错会说明剪贴板可能被别的程序占用、可以重试一次。返回 OK 只表示文本已在剪贴板上核对通过并已发出粘贴键；工具看不到应用里的单元格，所以 OK 不代表粘贴已经生效。粘贴前先点一下目标表格单元格，让键盘焦点落在表格网格上，粘完看截图核对。

录整张表时先定位左上角单元格，再一次粘贴全部行；修某一格时先定位该格，再粘贴值或公式。不要依赖上一批结束时留下的光标位置。

```json
{
  "actions_json": "[{\"action\":\"goto_cell\",\"cell\":\"A1\"},{\"action\":\"paste_block\",\"text\":\"a\\tb\\n1\\t2\"},{\"action\":\"screenshot\"}]"
}
```

### 长文本粘贴输入

- **阈值（`--paste-threshold`）**：当 `type` 文本长度超过 `--paste-threshold` 个字符（按 Unicode rune 计数，默认 `20`）时，自动写入系统剪贴板并通过 `Ctrl+V`（macOS 为 `Cmd+V`）粘贴，约 150ms 后尝试恢复原纯文本剪贴板内容；设为 `0` 禁用粘贴、一律逐字输入。写入剪贴板后会先回读，内容必须与 `text` 逐字相同才发送 `Ctrl+V`；回读失败、非文本或内容不一致时直接报错，不发送粘贴键，也不退回逐键输入。进入写剪贴板或粘贴后若失败则直接报错，不回退逐字输入以防重复。
- **非文本剪贴板保护**：支持 Windows、macOS（`osascript` + `pbpaste`）和 Linux（Wayland `wl-paste`、X11 `xclip`、WSL `powershell.exe`，以及 X11 `xsel` 保守退化；`tmux` 和 Termux 仅支持纯文本缓冲区）。若剪贴板当前仅含非文本内容（如截图、复制的文件，不含文本格式），`type` 会保持剪贴板不动，记录 `clipboard` 审计（`clipboard: "preserved"`、`fallback: "type"`、`reason: "non_text"`），并自动改道逐字输入（前置的 `--type-settle` 与受保护窗口检查照常生效）。剪贴板为空，或包含文本（含同时带文本和图片的富内容）时照常粘贴并恢复原文本；例外是在只装了 `xsel`、未装 `xclip` 的 X11 环境里，剪贴板为空也会改为逐字输入且审计原因记为 `non_text`，装上 `xclip` 即可准确区分。注意：macOS 和 Linux 目前仅通过单测和交叉编译验证，未在 macOS 真机或 Linux 真实剪贴板后端上实测。
- **恢复失败审计**：粘贴前读剪贴板失败或粘贴后写回原文本失败时，审计日志会记录 `clipboard: "not restored"` 及 `reason`（`read_failed` 或 `restore_failed`）。写入后回读失败或内容不一致时，审计记录 `clipboard: "not restored"` 及 `reason`（`readback_failed`、`readback_non_text` 或 `readback_mismatch`），动作返回错误且不发送粘贴键。

### 稳定延迟与 `type` 控制字符

- **焦点切换后稳定延迟（`--type-settle`）**：在可能切换焦点的动作（点击、拖拽、抬起鼠标、`key`、`hold_key`）之后紧跟 `type` 时，`robotgo-mcp` 会等待剩余的 `--type-settle` 时间窗（默认 `80ms`，设为 `0` 禁用）再执行输入。等待发生在受保护窗口检查之前，若焦点在等待期间切到受保护窗口，输入会被正常拦截。
- **输入后截图稳定延迟（`--screenshot-settle`）**：`screenshot` 和 `zoom` 会等到距上一个输入动作（点击、拖拽、按下或抬起鼠标、按键、输入、粘贴、滚动）至少 `--screenshot-settle`（默认 `500ms`，设为 `0` 禁用）再拍，让窗口切换的结果能拍进画面。已经过去的时间算在内，包括同一个 `batch` 里的 `wait`；前面没有输入动作的截图立即拍，移动鼠标不算输入。服务不会检查窗口是否真的切换完，电脑较慢时把值调大，或者在截图前加 `wait`：
  ```bash
  robotgo-mcp --screenshot-settle 800ms
  ```
- **点击之间的稳定延迟（`--click-settle`）**：点击（左键、右键、中键、双击、三击）或拖拽会等到距上一次点击至少 `--click-settle`（默认 `300ms`，设为 `0` 禁用）再发出，因为下拉框还在关闭时发出的点击会丢失。已经过去的时间算在内，包括同一个 `batch` 里的 `wait`；第一次点击立即发出，双击、三击内部的间隔不变。服务不会检查点的是不是下拉框，电脑较慢时把值调大：
  ```bash
  robotgo-mcp --click-settle 500ms
  ```
- **Windows 纯 Go 后端控制字符语义**：在 Windows 纯 Go 后端（`-tags win` / `-tags purego`）下，`Type` / `InputType` / `PostType` 会将 `\t` 作为 `VK_TAB`、将 `\n` / `\r` / `\r\n`（折叠为一次回车）作为 `VK_RETURN` 虚拟按键发送，随后等待 `pub.ControlKeySleep` 毫秒（默认 `80`，`<= 0` 时回退到 `pub.KeySleep`）。**注意**：由于 `\n` 现在会发送真实的回车键 `VK_RETURN`（而不再是 Unicode 字符事件），在单行输入框或「另存为」等对话框中执行 `type("x\n")` 会直接触发回车确认提交。

### HTTP 模式（远程）

HTTP 模式只监听回环地址。`--transport` 默认是 `stdio`，启用 HTTP 时使用 `--transport http`。`--addr` 覆盖 `ROBOTGO_MCP_ADDR`，其默认值为 `127.0.0.1:7788`。非回环地址会被拒绝。启动服务的进程环境中必须设置至少 32 字节的 `ROBOTGO_MCP_TOKEN`；没有 token 命令行参数，token 也不会写入日志。

带 `Origin` 头的请求会被拒绝，因此浏览器客户端无法连接，这是有意设计。如果使用 `left_mouse_down`，请配对调用 `left_mouse_up`：按住的鼠标键会在进程退出时释放，而不是在 HTTP 会话结束时释放。

#### 远程 Windows 部署

本节假定 Windows 是你日常使用的电脑：保持登录，服务运行在你已登录的桌面会话里。由 Windows 向运行 Claude Code 的机器（下称宿主机）发起反向 SSH 隧道。服务端和客户端都只使用回环地址。

> **风险：** agent 只能操作未锁定的桌面，所以服务运行期间，任何能接触到这台 Windows 的人也都能直接使用它。不用时用 Ctrl+C 停掉服务，并按 Win+L 锁屏。

1. 在宿主机上、robotgo 仓库根目录下，编译 Windows 可执行文件并生成 token。请在你自己的终端里运行，不要在 Claude Code 的 `!` 提示符里运行，以免 token 进入会话记录：

   ```sh
   CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags purego -o robotgo-mcp.exe ./cmd/robotgo-mcp
   export ROBOTGO_MCP_TOKEN="$(openssl rand -hex 32)"
   printf '%s\n' "$ROBOTGO_MCP_TOKEN"  # copy it once; start Claude Code from this same shell later
   ```

   ARM 版 Windows 使用 `GOARCH=arm64`。

2. 把 `robotgo-mcp.exe` 拷到 Windows 的 `%USERPROFILE%\bin`，例如在 Windows 的 PowerShell 里运行：

   ```powershell
   New-Item -ItemType Directory -Force "$env:USERPROFILE\bin" | Out-Null
   scp <user>@<host>:<path-to-robotgo>/robotgo-mcp.exe "$env:USERPROFILE\bin\"
   ```

3. 让 agent 工作期间桌面保持可用。在「设置」里把「如果你已离开，Windows 应在何时要求你重新登录」设为「从不」，关闭屏幕保护程序（或取消勾选「在恢复时显示登录屏幕」），关闭「动态锁」，并把睡眠设为「从不」。锁屏或睡眠时无法操作，睡眠还会断开隧道。

4. 在已登录桌面上打开的 PowerShell 窗口里启动服务。不要通过 SSH 启动：SSH 启动的进程运行在 session 0，没有桌面。在提示处粘贴 token；输入不会回显，也不会写进 PowerShell 历史：

   ```powershell
   $env:ROBOTGO_MCP_TOKEN = [System.Net.NetworkCredential]::new('', (Read-Host 'ROBOTGO_MCP_TOKEN' -AsSecureString)).Password
   & "$env:USERPROFILE\bin\robotgo-mcp.exe" --transport http --addr 127.0.0.1:7788
   ```

   保持这个窗口打开；关闭窗口或按 Ctrl+C 会停止服务。Windows 上的急停文件是 `%APPDATA%\robotgo-mcp\STOP`，审计日志是 `%APPDATA%\robotgo-mcp\actions.jsonl`：

   ```powershell
   New-Item -ItemType File -Force "$env:APPDATA\robotgo-mcp\STOP"  # emergency stop
   Remove-Item "$env:APPDATA\robotgo-mcp\STOP"  # resume
   ```

5. 在 Windows 上另开一个 PowerShell 窗口，建立反向隧道：

   ```powershell
   ssh -N -o ExitOnForwardFailure=yes -o ServerAliveInterval=30 -R 127.0.0.1:7788:127.0.0.1:7788 <user>@<host>
   ```

   这样宿主机上的 `127.0.0.1:7788` 就能到达服务。如果 Claude Code 运行在宿主机回环地址到不了的地方（例如容器里），其余各跳由你自己接通。要求是 Claude Code 能在它自己的回环地址上打开 `http://127.0.0.1:7788/mcp`。不要改让客户端连局域网或网桥地址（例如 `172.17.0.1`）：服务会以 403 拒绝非回环的 `Host` 头。每一跳都尽量只监听回环地址；某一跳监听非回环地址，就把端口暴露给了那个网络，只剩 token 一道门。

6. 在宿主机的 `.mcp.json` 中配置 Claude Code：

   ```json
   {
     "mcpServers": {
       "robotgo-remote": {
         "type": "http",
         "url": "http://127.0.0.1:7788/mcp",
         "headers": {
           "Authorization": "Bearer ${ROBOTGO_MCP_TOKEN}"
         }
       }
     }
   }
   ```

   在第 1 步 export 了 `ROBOTGO_MCP_TOKEN` 的那个 shell 里启动 Claude Code，并在询问时批准项目服务 `robotgo-remote`；批准之前，`claude mcp list` 会显示它为 `Pending approval`。然后检查：

   ```sh
   claude mcp list
   ```

   `robotgo-remote` 应显示 `Connected`。如果没有，在 Windows 上用 `Get-Content "$env:APPDATA\robotgo-mcp\actions.jsonl" -Tail 3` 查看审计日志的最后几行。`"reason":"auth"` 表示 token 没有送到，例如启动 Claude Code 的 shell 里没有设置 `ROBOTGO_MCP_TOKEN`。`"reason":"host"` 表示客户端用了非回环地址。没有新增的行，表示请求没有到达服务，请检查隧道。

header 中的 `${ROBOTGO_MCP_TOKEN}` 展开按 Claude Code 文档里的 `${VAR}` 写法配置，但尚未在这套部署上端到端确认。

### Ego 专用 Space（Windows HTTP，无需配置文件）

使用 `--ego` 启动：

```powershell
.\robotgo-mcp.exe --transport http --addr 127.0.0.1:7788 --ego
```

在同一个已登录的 Windows 账户下运行 Ego Lite 和 RobotGo。服务器从 `PATH` 查找原生 `ego-browser.exe`；也可用 `ROBOTGO_EGO_CLI` 指定可信程序的实际绝对路径。启动 RobotGo 或列出 MCP 工具都不会拉起 Ego Lite。首个通过检查的 `ego_*` 调用才运行 Ego CLI，按需拉起 Ego Lite；首次使用时创建专用 Space，同一次 Windows 开机内再次使用时核对原 Space 后复用。不需要手填 Space ID、标签页、网址或控件，也不需要授权文件。继续沿用原有的 Bearer token、STOP 和审计设置；`--ego` 不可与 `--dry-run` 同用。

- `ego_tabs` 列出标签页。页面操作只支持 Ego 的原生标签 `tab: "p1"`。用 `ego_open` 传入 `tab` 和 HTTP(S) `url`，在默认新标签页中加载网页；它不会覆盖已有网页。要切换网页，用接收相同字段的 `ego_navigate`。不提供关闭工具：实测版本的 Ego Lite 在关闭最后一个标签页后会移除专用 Space，导致无法复用。
- `ego_read` 和 `ego_screenshot` 接收 `tab`；读取返回有限长度的页面文字和可见控件，格式为 `[id, 标签名, 文字, type]`，输入框和按钮带 `type`。页面含有可见的内嵌网页（`iframe` 或 `frame`）时，读取结果（包括 `ego_batch` 里的读取）会多一个 `unread_frames`，例如 `"unread_frames":"1 embedded frame(s) on this page were not read; their content is missing from text and controls."`，表示这些内嵌网页没有读取；更里层嵌套的不计数。`frame_urls` 列出其中同站且不带查询参数的地址，最多 3 个。没有 ID 的链接只在 `links_note` 里报数量；要拿地址，就传可选的 `find`，例如 `{"tab":"p1","find":"年报"}`，返回文字里含有它的可见链接，最多 10 个，格式为 `"links":[["2026 年年报","https://example.com/reports"]]`，这时不返回页面文字和控件。两种地址都用 `ego_navigate` 打开，打开后先不带 `find` 读一次。`ego_screenshot` 图上的位置只在网页里有效，不能用来点桌面；点桌面前先用 `screenshot` 截一次桌面。`ego_scroll` 接收 `tab` 和 `direction`（`up` 或 `down`）。
- `ego_click` 接收 `tab` 和 `element`（当前页面中 `type=button` 按钮的 DOM ID，`<button>` 和 `<input>` 都可以；没有 ID 的见下一条）；`ego_fill` 还接收 `text`（最多 2,048 个 UTF-8 字节），只支持 textarea 和 `text`/`search` 输入框；含换行的文本只能填 textarea。不开放任意脚本、选择器、原始 CDP 或其他 Space。页面自己的事件处理可能有副作用；外发或提交前必须先由用户确认。
- 没有 DOM ID 的按钮，`ego_read` 列为 `button=<文字>`，例如 `["button=查询","INPUT","查询","button"]`；把这段文字原样作为 `element` 传给 `ego_click`，或 `ego_batch` 里的 `click`，例如 `{"tab":"p1","actions_json":"[{\"action\":\"fill\",\"element\":\"startDate\",\"text\":\"2026-01-05\"},{\"action\":\"click\",\"element\":\"button=查询\"}]"}`，再调 `ego_read` 看结果。文字必须完整一致；两个可见按钮同名、文字为空或超过 72 个字符的不列出，也不能点。一次读取最多列 12 个控件，有 ID 的排在前面。`fill` 仍然需要 ID。
- 点击得到确认后，如果同一标签页换了路由，或者重新加载了同一网站的页面（例如“查询”按钮提交表单），这一步算完成，批次就此结束，回执带 `stop_reason: "route_changed"`；用 `ego_read` 读新页面，不要重复点击。跳到别的网站、标签页被替换时仍是 `outcome_unknown`，写锁保留。点击返回 `ok` 只表示点到了，不表示网站接受了提交的内容。

原生脚本的输出和产物只保存在内存里，任务结束后默认保留 30 分钟，服务重启即丢。`--ego-script-result-ttl` 可改这个时间（1m～24h，Go 时长写法，需同时开 `--ego-script`），状态返回里的 `result_expires_at` 是每个任务的到期时间。超过 30 分钟的部分，产物只是尽力保留：已存产物会挡住新任务时，从最早的结果开始丢产物，`stdout`、`stderr` 保留，状态里带 `artifacts_evicted: true`。

原生脚本（`--ego-script`，`ego_script_start`）要表示失败请用 `throw`。脚本加载完之前调用 `process.exit`（包括顶层 `await` 挂起期间脚本自己的回调里调用），任务记为 `failed`，RobotGo 在 `stderr` 末尾追加一行说明。脚本返回之后以非 0 退出，记为 `outcome_unknown`，并占住唯一的脚本槽，直到离线恢复；以 0 退出记为 `succeeded`。用其他方式结束进程（`process.kill`、脚本返回前的 `process.reallyExit`、返回后非 0 的 `process.reallyExit`、崩溃）记为 `outcome_unknown`。

原生脚本的任务日志 `native-jobs.jsonl` 最多记 256 个任务。记满后，即使没有任务占着脚本槽，每个新 key 也都会被拒绝，报 `native script refused: job log full (256 entries); stop the service, then run: robotgo-mcp.exe ego-script-journal rotate`。真的有任务占着槽时仍报 `native script slot unavailable`。其他拒绝也写明原因，且都表示什么都没执行、没有记录任务：`workspace free space too low (free <n> MiB, required 8 MiB)`、`cannot read workspace free space`、`stop file present`、`stop file state unreadable`，处理好原因后再发同一个请求。日志满时离线轮换：先停掉 RobotGo，再用同一个 Windows 账户运行（不需要管理员权限）：

```powershell
.\robotgo-mcp.exe ego-script-journal rotate
```

RobotGo 还在运行，或者还有任务占着脚本槽（`outcome_unknown` 且没有恢复）时，它会拒绝，先按英文 README 的离线恢复步骤处理。否则它把旧日志改名为同目录下的 `native-jobs.<UTC 时间>.jsonl`（从不删除），新建一份记下所有旧 request key 的 `native-jobs.jsonl`，并打印一行，例如 `robotgo-mcp: native-jobs.jsonl archived native-jobs.20261209T120000Z.jsonl, retired 256 request keys`。之后照常启动 RobotGo，不要加 `--init-ego-script-journal`。

轮换之后，旧 request key 一律被拒绝，报 `native script request ID was used before a journal rotation; ...`：这次什么都没执行，旧任务的结果也读不到了，先核实它有没有生效，再决定要不要用新 key 重做。轮换中途被打断时，RobotGo 拒绝启动，`--init-ego-script-journal` 也会被拒绝，直到再运行一次同一条命令把轮换做完，不会丢 key。旧版程序读到轮换过的日志会拒绝启动。手工换掉的旧日志里的 key 不受保护。

遗留的运行目录：每个原生脚本在 `ROBOTGO_EGO_SCRIPT_WORKSPACE` 下有自己的目录 `ego-<32 位十六进制>`，里面有 `user.mjs`、`run.mjs`、`artifacts\`，正常结束后还有 `result`。运行结束时 RobotGo 删除这个目录，`outcome_unknown` 除外。删除失败时 stderr 会有一行 `robotgo-mcp: ego_script_cleanup_failed dir="ego-..." reason=...`（只有目录名和原因，不含路径）。删除前 RobotGo 会在目录里写一个空文件 `cleanup-ok`，表示这次运行有确定的结果；它只是记账标记，不是安全边界。启动时 RobotGo 删除带 `cleanup-ok` 的目录，并打印一行 `robotgo-mcp: ego_script_workspace_scan removed=<n> kept_unfinished=<n> kept_unfinished_bytes=<n> failed=<n>`；不带标记的目录（`outcome_unknown`、被中断的运行、旧版本留下的）、名字不是 `ego-` 加 32 位小写十六进制的任何东西、`native-jobs.jsonl`（它在 `%APPDATA%\robotgo-mcp-ego-space`，不在工作区）都不会碰。写标记时卷已满的话，已结束的目录也会被保留并算作未结束。列出 RobotGo 保留的目录和清理带标记目录的 PowerShell 命令见英文 README；`outcome_unknown` 的目录是对应任务的证据，恢复该任务之前不要删。永远不要删 `native-jobs.jsonl` 和归档的 `native-jobs.<时间>.jsonl`，也不要为腾空间删工作区以外的东西。

要提交脚本**文件**，而不是把源码贴进 `ego_script_start`，在能访问 MCP 地址的机器上（例如经 7788 隧道）用客户端子命令 `robotgo-mcp ego-run`。它读文件、启动任务、轮询到结束、打印结果，大段源码不用手抄：

```sh
CGO_ENABLED=0 go build -tags x11 -o robotgo-mcp ./cmd/robotgo-mcp
export ROBOTGO_EGO_SCRIPT_TOKEN=...   # 脚本 bearer，不要写在命令行参数里
./robotgo-mcp ego-run --request-id mail-probe-1 out/probe-1.mjs
```

- bearer 只从 `ROBOTGO_EGO_SCRIPT_TOKEN` 读，只放在 `Authorization` 请求头里。`--url` 默认 `http://127.0.0.1:7788/mcp`；`-` 从 stdin 读源码；`--timeout-seconds` 原样传给服务端。
- 启动前在 stderr 打印 `request_id=<id>`（不传 `--request-id` 时自动生成）。用同一个 `--request-id` 再跑一次，取回的是同一个任务；同一件事不要换新 id。
- stdout：`state=<状态> exit_code=<n|unknown> request_id=<id> job_id=<id>`，每个产物一行 `artifact <id> <名字> <大小> bytes sha256=<hex>`，然后是 `--- stdout ---` 和 `--- stderr ---` 两段任务输出。
- 退出码：0 成功；1 失败或没有启动；2 什么都没发出（参数错、源码超过 64 KiB、没有 token、地址不通或 401）；3 结果未知，包括按 Ctrl-C——它只停止等待，不会取消任务。
- PARAMS 块里 `action` 为 `send` 的邮件源码，不带 `--confirmed` 就拒绝提交。只在用户确认发送之后才加。

要一步完成发信模板（`docs/ego-webmail/webmail.mjs`，已编进程序）的填参和提交，用 `robotgo-mcp webmail`。它按 `docs/ego-webmail/pack.mjs` 的方式打包，像 `ego-run` 一样逐份提交，只打印终态和模板的 `M3X8_RESULT` 那一行：

```sh
./robotgo-mcp webmail probe --space 18 --request-id mail-probe-1
./robotgo-mcp webmail compose --space 18 --subject-file s.txt --body-file b.txt \
  --attach guide.md --attach notes.md --request-id mail-compose-1
./robotgo-mcp webmail send --confirmed --space 18 --subject-file s.txt \
  --body-file b.txt --attach guide.md --attach notes.md --request-id mail-send-1
```

- 选项：`--space`（必填）；`--subject-file`、`--body-file`（去掉末尾一个换行）；可重复的 `--attach`；`--site`、`--tab`；`--request-id`、`--timeout-seconds`、`--url` 与 `ego-run` 相同。`probe` 不带正文；`probe` 和 `send` 只打包附件名，不读文件。`probe` 只报告用 `--attach` 列出的附件，不列时 `attachments` 永远为空，这不表示附件丢了；`send` 要列出全部附件。
- 不带 `--confirmed` 的 `send` 直接拒绝，什么都不发出。只在用户确认发送之后才加。
- compose 的附件放不进一份 64 KiB 源码时，拆成几份依次提交。发出任何请求之前，stderr 打印 `robotgo-mcp webmail: request_id=<id> sources=<n>`；第 `i` 份的 request_id 是 `<id>-<i>`。输入不变时用同一个 `--request-id` 再跑，取回的是同一批任务；改了正文或附件就是新的一次。
- stdout 每份两行：`state=<状态> exit_code=<n|unknown> request_id=<id>-<i> job_id=<id>`，然后是 `M3X8_RESULT {json}`。任务没有成功或没有结果行时，改为打印 `ego-run` 的完整输出。遇到失败或 `"ok":false` 就停，不再提交后面的份。
- 退出码：0 每份结果都是 `"ok":true`；1 任务失败或结果为 `"ok":false`；2 什么都没发出（参数错、附件读不了或太大、`send` 没带 `--confirmed`、没有 token、地址不通或 401）；3 结果未知，包括按 Ctrl-C。

私有状态保存在 `%APPDATA%\robotgo-mcp-ego-space`。`ego_tabs` 会复用身份匹配的 Space。如果 Ego 确认已保存的专用或临时 Space ID 不存在，本次调用可以创建一个独立的临时 Space，结果标注 `space_mode: "temporary"`。重启 RobotGo 后，须先调用 `ego_tabs` 再使用已保存的临时 Space。原专用 Space 的状态不动；被替换的临时身份和待写标记（如有）会归档。不会跨 Space 重放写入。临时 Space 创建结果不明时，`ego_tabs` 只在随机名称、唯一的 agent 所有 ID 和标签读取均通过核验后接回已创建的 Space，不会重试创建。只读调用因本次时限到期（20 秒上限，或调用方更早的截止时间）而失败时，返回 `reason: "timeout"`，可以再调一次。如果这次 `ego_tabs` 已经新建了替换用的临时 Space，则返回 `reason: "space_replaced_retry"`：再调一次 `ego_tabs`，只要该 Space 还在，就直接列出它，不会再新建。第二次仍然失败时，停下检查 Ego。Ego 单独重启后，可能把原专用 Space 的 ID 分给新的临时 Space；创建前该 ID 不存在、且随机名称和 agent 归属核验通过时接受。已保存的 ID 被 Ego 分给了其他 Space、且整个列表里都找不到保存的随机名称时，按 Space 不存在处理，不会打开占用它的 Space；如果该名称出现在别的 ID 下，仍然拒绝。Windows 开机已变化、身份不匹配，或列表无法读取或格式异常时不触发回退；桌面工具仍可用。未确认的写入会在该 Space 上保留写锁；不要重试、通过删除状态解锁或用桌面工具重做。要恢复写入，由用户先核对页面，再在 Ego 里关掉这个 Space；下一次 `ego_tabs` 会新建临时 Space，未确认的那次写入不会在新 Space 里重放。只有下面 `boot_changed` 的重置才需要手动移动状态文件。回到仅桌面模式时，停止服务并移除 `--ego` 再启动。

`denied` 结果带固定的 `reason`，有下一步可做时再带 `hint`。`tab_not_web`、`tab_unavailable`、`tab_occupied`、`element_unavailable`、`page_changed`、`space_absent` 表示前置条件不满足、没有派发任何动作；`arguments` 表示参数无效，例如 `ego_batch` 里写了 `fill`、`click`、`read` 以外的动作；参数在派发之前就检查，所以什么都没有发出，改正后可以再调，例如 `{"hint":"The arguments are invalid. Nothing was sent, and this is not a permission refusal: correct them and call again. ego_batch takes 1 to 12 actions, only these three: fill (element, text), click (element) and read (no other fields). element is a control name copied exactly from the first column of ego_read, never a CSS selector; a button without an ID is named button=\u003clabel\u003e.","reason":"arguments","status":"denied"}`；`stopped` 表示停止文件生效；`page_busy` 表示动作发出之前页面 3 秒内没有响应（通常是页面在跑脚本），所以什么都没有发出，也没有加写锁，等几秒再调即可（`ego_tabs` 照常可用），例如 `{"hint":"The page is running a script and is not responding. Nothing was sent. Wait a few seconds and call again; ego_tabs still works.","reason":"page_busy","space_mode":"temporary","status":"denied"}`；`browser_or_guard` 是未归类的失败。`boot_changed` 表示保存 Space 之后 Windows 重启过。重置方法：停止服务，先核对未确认的写操作是否已经生效，把 `%APPDATA%\robotgo-mcp-ego-space` 里的 `space*.json`、`ego-write-pending`、`ego-temporary-write-pending`（存在的话）移到备份目录，保留 `native-jobs.jsonl`，再启动服务。

`reason: "space_unavailable"` 表示 RobotGo 自己的状态检查拒绝了本次调用，没有碰任何页面。`creation_unconfirmed`、`audit_failed`、`state_write_failed` 这三种情况下，Ego 里可能已经建好了替换用的 Space；其他代码表示没有创建或替换任何 Space。结果带一个固定的 `detail`，说明是哪一项检查，例如 `{"detail":"primary_unconfirmed","reason":"space_unavailable","status":"denied"}`；同一个代码还会写进审计日志，例如 `{"ts":"2026-12-06T15:42:44Z","kind":"ego_action","fields":{"control":"primary_unconfirmed","duration_ms":3,"operation":"temporary_tabs","phase":"refused"}}`。这里的 `detail` 不是上文桥接返回的 `reason: space_absent`。代码含义：`space_absent`（Ego 里已经没有保存的 Space；先调 `ego_tabs`，它可以新建替换的 Space）；`verify_failed`（没能向 Ego 确认保存的 Space 是否还在，所以不替换；检查 Ego 是否在运行，再调 `ego_tabs`）；`state_missing`、`state_invalid`、`state_unreadable`（保存的身份文件缺失、格式异常或打不开）；`identity_incomplete`（保存的 Space 没有确认过的 ID）；`retire_refused`、`primary_unconfirmed`（保存的身份不足以确认，不能替换临时 Space）；`unresolved_state`（之前的创建或写标记还没处理）；`guard_blocked`（guard 或审计日志拒绝了这一步）；`creation_unconfirmed`（创建已开始但没能确认，不会重试）；`audit_failed`（创建后写审计失败）；`state_write_failed`（状态目录写不进去）；`other`。上文只有 `boot_changed` 有重置步骤；其他代码请先停下，检查 Ego 和审计日志，并把代码报告出来。

时限：`ego_open`、`ego_navigate` 要等页面加载，时限 50 秒；专属 Space 的其他调用 20 秒。创建或恢复 Space（例如 Ego 冷启动）另有 30 秒，不占用后面那次调用的时限。所以单次调用最长：冷启动加导航 80 秒，冷启动加其他写操作 50 秒，`ego_tabs` 第一次运行后发现 Space 已消失并重建的情况 100 秒；MCP 客户端的工具超时请设得比这个更长。桥接脚本自己的 `page.goto` 超时是 40 秒。用 STOP 文件停止会在下一个检查点生效，最长要等一个时限才被发现。超过时限的行为不变：写操作返回 `outcome_unknown` 并保持写锁，例如 `{"hint":"The write may or may not have happened. Do not repeat it. Further writes stay locked; reads still work.","space_mode":"temporary","status":"outcome_unknown"}`；读操作返回 `denied`，`reason` 为 `timeout`。

被拒的 `ego_batch` 对导致停止的那一步给出同样的 `reason` 和 `hint`；`batch.completed` 是已经完成的步数。因 `stop_reason: "route_changed"` 停止的批次没有 `reason`。

阶段耗时：桥接脚本的每一次运行都会多写一行审计。专属 Space 的一次调用是一次运行，`ego_tabs` 重建已消失的 Space 时是两次，这些行写在该次调用自己的最后一行之后；创建、检查或恢复 Space 是单独的一次运行（`operation` 为 `create`、`verify` 或 `recover`），那一次运行一结束就写。固定绑定的读是一次运行；固定绑定的写是三次，按 `run` 编号：1 核对绑定的页面，2 执行动作，3 读回页面，所以一次写有三行不是重试。例如 `{"ts":"2026-12-07T06:15:21Z","kind":"ego_action","fields":{"control":"","duration_ms":4068,"end":"done","marks":8,"operation":"temporary_navigate","phase":"stages","run":1,"stages":"prepare=166,launch=240,claim=3,check_stop=1,find_space=21,list_tabs=2,check_tab=2,action=3560,verify=14,report=60","stuck":""}}`（数字仅作示意）。`run` 是同一次调用里的第几次运行，从 1 起；`end` 是 `done`、`timeout`、`canceled`、`output_limit`、`exit_error` 或 `record_error`；`marks` 是脚本报告了多少个阶段标记；`stuck` 是 `end` 不是 `done` 时正在进行的阶段（脚本一个标记都没报告时为 `no_marks`）；超时或取消杀掉 Ego CLI 之后脚本补写的标记不计入 `stuck` 和 `stages`，`marks` 仍按收到的合法标记数计，`late_marks` 是因此被丢掉的条数（没有 `late_marks` 字段就表示 0）；`stages` 按顺序列出 `名字=毫秒`，一个阶段持续到下一个阶段开始。没跑完的运行也能看到停在哪里：标记是追加到文件里的（运行私有目录里的 `stages.log`，进程结束后读一次，最多 2 KiB、48 个标记），不是写到输出里，被杀掉的 Ego CLI 会丢掉输出；这个文件和输出的 16 KiB 上限互相独立。标记不参与任何结果的判断，这一行审计写失败也不改变调用方看到的结果。各阶段：`prepare`（构造请求和私有目录）、`launch`（启动 Ego CLI，直到脚本的第一个标记）、`claim`（领取请求）、`check_stop`（读 STOP 文件）、`check_owner`（确认 Ego 仍把这个 Space 列为代理所有）、`find_space`（查找 Space）、`list_tabs`（列出标签页）、`check_tab`（重新核对标签页和文档）、`pin_document`（固定页面文档）、`create_space`（请 Ego 创建 Space）、`action`（真正的浏览器动作：导航、读取、点击、填写、滚动、截图或新建标签页）、`verify`（事后确认结果）、`report`（整理并输出结果，直到进程退出，所以脚本结束到进程结束的时间就在这一段里）。把一行拆开：`dict((n, int(ms)) for n, ms in (p.split("=") for p in stages.split(",") if "=" in p))`。

## Authors

- [作者 Evans](https://github.com/vcaesar)
- [维护者](https://github.com/orgs/go-vgo/people)

## Plans

- 更好的多屏支持
- 更新窗口句柄

## Contributors

- 完整的贡献者列表请见[贡献者页面](https://github.com/go-vgo/robotgo/graphs/contributors)。
- 请参阅[贡献指南](https://github.com/go-vgo/robotgo/blob/master/CONTRIBUTING.md)。

## License

Robotgo 主要依据 “Apache License (Version 2.0)” 的条款进行分发，部分内容受各类 BSD 风格许可证约束。

详见 [LICENSE-APACHE](http://www.apache.org/licenses/LICENSE-2.0)、[LICENSE](https://github.com/go-vgo/robotgo/blob/master/LICENSE)。
