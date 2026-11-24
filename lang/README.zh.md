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

使用 `--ego` 启动，不用传 `--ego-config`：

```powershell
.\robotgo-mcp.exe --transport http --addr 127.0.0.1:7788 --ego
```

在同一个已登录的 Windows 账户下运行 Ego Lite 和 RobotGo。服务器从 `PATH` 查找原生 `ego-browser.exe`；也可用 `ROBOTGO_EGO_CLI` 指定可信程序的实际绝对路径。启动 RobotGo 或列出 MCP 工具都不会拉起 Ego Lite。首个通过检查的 `ego_*` 调用才运行 Ego CLI，按需拉起 Ego Lite；首次使用时创建专用 Space，同一次 Windows 开机内再次使用时核对原 Space 后复用。不需要手填 Space ID、标签页、网址或控件，也不需要授权文件。继续沿用原有的 Bearer token、STOP 和审计设置；`--ego` 不可与 `--ego-config` 或 `--dry-run` 同用。

- `ego_tabs` 列出标签页。页面操作只支持 Ego 的原生标签 `tab: "p1"`。用 `ego_open` 传入 `tab` 和 HTTP(S) `url`，在默认新标签页中加载网页；它不会覆盖已有网页。要切换网页，用接收相同字段的 `ego_navigate`。不提供关闭工具：实测版本的 Ego Lite 在关闭最后一个标签页后会移除专用 Space，导致无法复用。
- `ego_read` 和 `ego_screenshot` 接收 `tab`；读取返回有限长度的页面文字和可见控件 ID。`ego_scroll` 接收 `tab` 和 `direction`（`up` 或 `down`）。
- `ego_click` 接收 `tab` 和 `element`（当前页面中非提交按钮的 DOM ID）；`ego_fill` 还接收 `text`（最多 2,048 个 UTF-8 字节）。不开放任意脚本、选择器、原始 CDP 或其他 Space。页面自己的事件处理可能有副作用；外发或提交前必须先由用户确认。

私有状态保存在 `%APPDATA%\robotgo-mcp-ego-space`。`ego_tabs` 会复用身份匹配的 Space。如果 Ego 确认已保存的专用或临时 Space ID 不存在，本次调用可以创建一个独立的临时 Space，结果标注 `space_mode: "temporary"`。重启 RobotGo 后，须先调用 `ego_tabs` 再使用已保存的临时 Space。原专用 Space 的状态不动；被替换的临时身份和待写标记（如有）会归档。不会跨 Space 重放写入。临时 Space 创建结果不明时，`ego_tabs` 只在随机名称、唯一的 agent 所有 ID 和标签读取均通过核验后接回已创建的 Space，不会重试创建。Windows 开机已变化、身份不匹配，或列表无法读取或格式异常时不触发回退；桌面工具仍可用。未确认的写入会保留写锁；不要重试、通过删除状态解锁或用桌面工具重做。回到仅桌面模式时，停止服务并移除 `--ego` 再启动。

### 固定页面 Ego 工具（`--ego-config`）

在同一个已登录的 Windows 桌面账户下运行原生 Ego Lite CLI 和 RobotGo。先准备一个专用页面，审核控件行为，再绑定一个现有的 `agent` 所有的 Ego Space。在本机 Ego CLI 中用 `listTaskSpaces()` 查看 Space ID 和所有权，用该 Space 的 `task.tabs()` 查看标签、target ID 和精确 URL。Ego 工具不提供导航、任意脚本、任意选择器，也不进入 `batch`。绑定页面不是沙箱：只授权行为可信的控件，不授权会提交或外发数据的控件。

在本机保存 JSON 授权文件，把以下示例值换成你在本机核对过的值：

```json
{
  "space_id": 5,
  "label": "p1",
  "target_id": "fixture-target",
  "url": "http://127.0.0.1:8080/form",
  "cli": "C:\\Tools\\Ego\\ego-browser.exe",
  "controls": [
    {"name": "input", "id": "q", "operations": ["read", "fill"]},
    {"name": "apply", "id": "apply", "operations": ["click"]},
    {"name": "result", "id": "result", "operations": ["read"]}
  ]
}
```

URL 须为规范化的 HTTPS 或回环 HTTP，包含明确路径，不含片段或用户信息。`name` 是客户端使用的逻辑名；`id` 是字面 DOM ID，不是选择器。读取支持 text/search 输入框、textarea 和 output；填写支持可编辑的 text/search 输入框和 textarea；点击仅支持 `button[type=button]`。CLI 必须指向本机固定盘上可信原生程序的**实际绝对路径**，不要使用 `PATH` 别名或重定向路径。

授权文件须由 RobotGo 运行账户拥有，使用受保护的 DACL，不继承权限，也不授权其他普通用户（允许 SYSTEM 和 Administrators）。可在同一账户下运行以下命令，仅给刚创建的授权文件设置当前账户专用权限：

```powershell
$config = 'C:\RobotGo\ego-binding.json'  # 刚创建的授权文件
$sid = [Security.Principal.WindowsIdentity]::GetCurrent().User
$acl = [Security.AccessControl.FileSecurity]::new()
$acl.SetOwner($sid)
$acl.SetAccessRuleProtection($true, $false)
$acl.AddAccessRule([Security.AccessControl.FileSystemAccessRule]::new($sid, 'FullControl', 'Allow'))
Set-Acl -LiteralPath $config -AclObject $acl
& "$env:USERPROFILE\bin\robotgo-mcp.exe" --transport http --addr 127.0.0.1:7788 --ego-config $config
```

继续使用上文的 Bearer token 和 `/mcp` 配置。Ego 不能与 `--dry-run` 同时启用，沿用现有的 `--stop-file` 和 `--audit-log` 设置。

| 工具 | 参数 |
| --- | --- |
| `ego_read` | `{}`；成功时返回授权字段的 `values` 和 `observation` |
| `ego_fill` | `control`、`observation`、`text`（最多 256 个 UTF-8 字节） |
| `ego_click` | `control`、`observation` |

每次写入前先读。观察凭据 30 秒过期，只能用于一次写入；再次读取会替换旧凭据，页面重载会使旧文档绑定失效。结果状态为 `ok`、`denied`（附 `reason`）或 `outcome_unknown`。遇到 `outcome_unknown` **不要重试，也不要用桌面工具重做**。未启用 STOP 时仍可读取核对，但读取和重启都不会解锁写入。未决标记保存在 `%APPDATA%\robotgo-mcp-ego`；不要通过删除标记来恢复写入。应停止操作，由本机操作者确认实际效果以及是否仍有在途动作；没有远程解锁工具。

创建配置的 STOP 文件可拦截新请求和还未到达动作边界的写入，但不能撤销已经发往浏览器的动作。`ego_action` 审计记录包含阶段、逻辑操作／控件和整数 `duration_ms`，即从进入控制器到该阶段的耗时；不记录页面值、填写文本、凭据或原始 CLI 输出。回滚时先停止候选实例，再不带 `--ego-config` 重启，桌面工具和 `batch` 仍可用。保留未决标记供调查。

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
