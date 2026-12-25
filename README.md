# Robotgo

<p align="center">
  <img src="docs/robotgo-logo.svg" width="560" alt="RobotGo logo — a robot with a mouse pointer" />
</p>

<!-- <img align="right" src="https://raw.githubusercontent.com/go-vgo/robotgo/master/logo.jpg"> -->

[![Build Status](https://github.com/go-vgo/robotgo/workflows/Go/badge.svg)](https://github.com/go-vgo/robotgo/commits/master)
[![CircleCI Status](https://circleci.com/gh/go-vgo/robotgo.svg?style=shield)](https://circleci.com/gh/go-vgo/robotgo)
[![codecov](https://codecov.io/gh/go-vgo/robotgo/branch/master/graph/badge.svg)](https://codecov.io/gh/go-vgo/robotgo)
[![golangci-lint](https://github.com/go-vgo/robotgo/actions/workflows/lint.yml/badge.svg)](https://github.com/go-vgo/robotgo/actions/workflows/lint.yml)
[![GoDoc](https://pkg.go.dev/badge/github.com/go-vgo/robotgo?status.svg)](https://pkg.go.dev/github.com/go-vgo/robotgo?tab=doc)
[![GitHub release](https://img.shields.io/github/release/go-vgo/robotgo.svg)](https://github.com/go-vgo/robotgo/releases/latest)
<a href="https://discord.gg/npPb3NzE4A"><img src="https://img.shields.io/discord/1484658282777018551.svg?logo=discord&logoColor=white&label=Discord&color=5865F2" alt="Join the Discord chat at https://discord.gg/npPb3NzE4A"></a>

English | [简体中文](lang/README.zh.md) | [繁體中文](lang/README.zht.md) | [日本語](lang/README.ja.md) | [한국어](lang/README.ko.md) | [Français](lang/README.fr.md) | [Deutsch](lang/README.de.md) | [Español](lang/README.es.md) | [Русский](lang/README.ru.md) | [Português](lang/README.pt.md)

> Golang Desktop Automation, auto test and AI Computer Use. <br>
> Control the mouse, keyboard, read the screen, process, Window Handle, image and bitmap and global event listener.

RobotGo supports Mac, Windows, and Linux; and robotgo supports arm64 and x86-amd64.

I build [Codg](https://github.com/vcaesar/codg) now, Easy code and work AI agent system: auto, asynchronous, concurrency, efficiently and High accuracy

<p align="center">
<a href="https://github.com/vcaesar/codg" rel="nofollow">
<!-- <img width="800" alt="Codg Demo" src="https://github.com/vcaesar/codg/raw/main/demo/26-04.png" /> -->
<img width="800" alt="Codg Demo" src="https://github.com/vcaesar/codg/raw/main/demo/26-04-1.png" />
</a>
</p>

[RobotGo-Pro](https://github.com/vcaesar/robotgo-pro) get the JavaScript, Python, Lua and others version, tech supports, new features and newest robotgo version ("no open-source version now").

## Contents

- [Docs](#docs)
- [Donate](#Donate)
- [Binding](#binding)
- [Requirements](#requirements)
- [Cgo-free Builds](#cgo-free-builds)
- [Installation](#installation)
- [Update](#update)
- [Examples](#examples)
- [Type Conversion and keys](https://github.com/go-vgo/robotgo/blob/master/docs/keys.md)
- [Cross-Compiling](https://github.com/go-vgo/robotgo/blob/master/docs/install.md#crosscompiling)
- [Computer Use MCP](#computer-use-mcp)
- [Authors](#authors)
- [Plans](#plans)
- [License](#license)

## Docs

- [GoDoc](https://godoc.org/github.com/go-vgo/robotgo) <br>
- [API Docs](https://github.com/go-vgo/robotgo/blob/master/docs/doc.md) (Deprecated, no updated)

## Donate

Donors and sponsors, or others, Contact: vzvway@gmail.com

## Binding

[ADB](https://github.com/vcaesar/adb), packaging android adb and ios wda, robotgo compatible API.

## Requirements

**Go 1.26+** (see [go.mod](go.mod)) and one backend:

- **Default (Cgo):** `CGO_ENABLED=1`, a C compiler and the platform libraries below.
- **Pure Go (experimental):** no C toolchain; see [Cgo-free Builds](#cgo-free-builds).

Both need the [feature-specific dependencies](#feature-specific-dependencies)
for the features you use.

### Default Cgo setup

#### macOS

Go and the Xcode Command Line Tools (Clang):

```sh
brew install go
xcode-select --install
```

**Permissions (Cgo and pure Go):** in **System Settings > Privacy & Security**,
grant the app or terminal **Accessibility** (input) and **Screen Recording**
(capture).

#### Windows

```powershell
winget install GoLang.Go
```

Plus **one** C toolchain. [LLVM-MinGW](https://github.com/mstorsjo/llvm-mingw):

```powershell
winget install MartinStorsjo.LLVM-MinGW.UCRT
$env:CC = "clang"
```

Or [MinGW-w64 (WinLibs)](https://winlibs.com/):

```powershell
winget install BrechtSanders.WinLibs.POSIX.UCRT
$env:CC = "gcc"
```

The toolchain's `bin` (e.g. `C:\mingw64\bin`) must be on `PATH` and match
`GOARCH`. Any other Cgo-compatible compiler, such as a manual
[MinGW-w64](https://sourceforge.net/projects/mingw-w64/files) install, also works.

[Bitmap](https://github.com/vcaesar/bitmap) ships libpng for MinGW-w64 only;
with another toolchain, build libpng yourself.

#### Linux (X11)

Build: GCC, libc headers, X11/XTest headers. Runtime: an X server with XTEST
and `DISPLAY` set. For native Wayland, see [Cgo-free Builds](#cgo-free-builds).

**Ubuntu / Debian:**

```sh
# Go (Snap if the distro package is too old)
sudo snap install go --classic
# or: sudo apt install golang

# Core (Cgo): compiler, libc, X11, XTest
sudo apt install gcc libc6-dev libx11-dev xorg-dev libxtst-dev

# Clipboard (X11)
sudo apt install xsel xclip

# Bitmap: libpng
sudo apt install libpng++-dev

# GoHook: XCB, XKB
sudo apt install xcb libxcb-xkb-dev x11-xkb-utils libx11-xcb-dev libxkbcommon-x11-dev libxkbcommon-dev
```

**Fedora:**

```sh
# Core (Cgo): compiler, libc, X11, XTest
sudo dnf install gcc glibc-devel libX11-devel libXtst-devel

# Clipboard (X11)
sudo dnf install xsel xclip

# Bitmap: libpng
sudo dnf install libpng-devel

# GoHook: XKB (Fedora < 34: xorg-x11-xkb-utils-devel instead of xkbcomp-devel)
sudo dnf install libxkbcommon-devel libxkbcommon-x11-devel xkbcomp-devel
```

### Feature-specific dependencies

Needed on top of the core setup, only for the features you use:

- **Linux clipboard (Cgo and pure Go):** `xclip` or `xsel` on X11;
  `wl-clipboard` on Wayland:

  ```sh
  sudo apt install wl-clipboard   # Ubuntu / Debian
  sudo dnf install wl-clipboard   # Fedora
  ```

- **[Bitmap](https://github.com/vcaesar/bitmap):** libpng headers.
- **[GoHook](https://github.com/robotn/gohook):** XCB/XKB headers on Linux.

Bitmap and GoHook are separate Cgo packages; a pure-Go RobotGo backend does not
remove their C requirements.

## Cgo-free Builds

**Experimental pure-Go backends** build and cross-compile with `CGO_ENABLED=0`
(no GCC, MinGW, Xcode or X11 headers). Same import path and API; a **build tag**
selects the backend — `CGO_ENABLED=0` alone selects nothing.

| Target `GOOS` | Build tag | Package             | Runtime requirements                                             |
| ------------- | --------- | ------------------- | ---------------------------------------------------------------- |
| `windows`     | `win`     | [win](win/)         | Win32 only, no extra runtime                                     |
| `darwin`      | `mac`     | [darwin](darwin/)   | System frameworks and [privacy permissions](#macos)              |
| `linux`       | `x11`     | [x11](x11/)         | X server with XTEST, `DISPLAY` set                               |
| `linux`       | `wayland` | [wayland](wayland/) | wlroots compositor, see [Wayland](#wayland)                      |
| `linux`       | `libei`   | [libei](libei/)     | RemoteDesktop portal (GNOME/KDE), see [libei](#libei-gnome--kde) |

**`purego`** is a shortcut: `mac` on macOS, `win` on Windows, `wayland` on
Linux. Add `x11` or `libei` to override on Linux (`-tags "purego,x11"`).

Use **one backend tag** matching `GOOS`; combinations such as `x11,libei` fail
to compile (`purego` plus one Linux override is the only exception).

### Build commands

```sh
# Current OS
CGO_ENABLED=0 go build -tags purego .

# Cross-compile
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags win .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -tags mac .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -tags x11 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -tags wayland .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -tags libei .
```

PowerShell: `$env:CGO_ENABLED = "0"; go build -tags purego .`

Build the module root (`.`) or your own package, not `./...`: `examples/` and
some subpackages need Cgo-only APIs.

### Limitations

The runtime requirements above still apply. Cgo-only APIs such as
`CaptureScreen` / `FreeBitmap` do not exist; use `CaptureImg`. Unsupported
operations return `ErrNotSupported` (or an empty result).

- **`mac`:** window management (`GetTitle`, `GetBounds`, `ActivePid`,
  `ActiveName`, `MinWindow`, `MaxWindow`, `CloseWindow`) uses Accessibility
  and needs the Accessibility permission; `MaxWindow` toggles native full
  screen and `GetClient` equals `GetBounds`.
- **`wayland`, `libei`:** `Location()` returns the last position injected by
  RobotGo, not the physical cursor. Clipboard needs `wl-clipboard`.

#### Wayland

A wlroots compositor (Sway, Hyprland, Wayfire, ...) with `WAYLAND_DISPLAY` and
`XDG_RUNTIME_DIR` set, exposing:

| Feature           | Protocol global                    |
| ----------------- | ---------------------------------- |
| Mouse control     | `zwlr_virtual_pointer_manager_v1`  |
| Keyboard control  | `zwp_virtual_keyboard_manager_v1`  |
| Screen capture    | `zwlr_screencopy_manager_v1`       |
| Window management | `zwlr_foreign_toplevel_manager_v1` |

GNOME and KDE do not provide these protocols; use `libei` there.

#### libei (GNOME / KDE)

Input goes through the `xdg-desktop-portal` **RemoteDesktop** D-Bus interface:
needs a session bus, `xdg-desktop-portal` and a backend implementing it
(`xdg-desktop-portal-gnome`, `-kde` or `-wlr`). The first run shows a consent
dialog; the restore token is cached under `$XDG_STATE_HOME/robotgo`.

Absolute motion uses a linked ScreenCast stream (default); set
`libei.LinkScreenCast = false` for relative motion only. Screen capture and
window management report `ErrNotSupported`.

## Installation

```sh
go get github.com/go-vgo/robotgo
```

```go
import "github.com/go-vgo/robotgo"
```

`png.h: No such file or directory` with Bitmap: see its libpng requirements and
[issues/47](https://github.com/go-vgo/robotgo/issues/47).

## Update

```sh
go get -u github.com/go-vgo/robotgo
```

Note go1.10.x C file compilation cache problem, [golang #24355](https://github.com/golang/go/issues/24355).
`go mod vendor` problem, [golang #26366](https://github.com/golang/go/issues/26366).

## [Examples](https://github.com/go-vgo/robotgo/blob/master/examples)

#### [Mouse](https://github.com/go-vgo/robotgo/blob/master/examples/mouse/main.go)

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

  // Check the returned errors, invalid arguments return an error
  if err := robotgo.ScrollDir(10, "forward"); err != nil {
    fmt.Println("robotgo.ScrollDir error:", err)
  }

  // Backends differ: Cgo returns an error, pure Go does a single left click and returns nil
  if err := robotgo.Click("left", "double"); err != nil {
    fmt.Println("robotgo.Click error:", err)
  }

  // MoveSmoothRelative reports a failed smooth move as ErrSmoothMove
  err := robotgo.MoveSmoothRelative(10, -10)
  if errors.Is(err, robotgo.ErrSmoothMove) {
    fmt.Println("smooth move failed:", err)
  }

  // Pure-Go backends return ErrNotSupported for unsupported operations
  err = robotgo.Move(100, 200)
  if errors.Is(err, robotgo.ErrNotSupported) {
    fmt.Println("robotgo.Move is not supported by this backend")
  }
}
```

#### [Keyboard](https://github.com/go-vgo/robotgo/blob/master/examples/key/main.go)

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

  // Unknown key names return an error instead of pressing a wrong key
  if err := robotgo.KeyTap("notakey"); err != nil {
    fmt.Println("robotgo.KeyTap error:", err)
  }

  // TypeStr returns the first typing error, Type only returns the count
  if err := robotgo.TypeStr("Hello, 世界"); err != nil {
    fmt.Println("robotgo.TypeStr error:", err)
  }

  // Hold a modifier, then always release it and check both errors
  if err := robotgo.KeyDown("shift"); err == nil {
    err = errors.Join(robotgo.KeyTap("a"), robotgo.KeyUp("shift"))
    if err != nil {
      fmt.Println("shift + a error:", err)
    }
  }
}
```

#### [Screen](https://github.com/go-vgo/robotgo/blob/master/examples/screen/main.go)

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

#### [Bitmap](https://github.com/vcaesar/bitmap/blob/main/examples/main.go)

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

#### [Event](https://github.com/robotn/gohook/blob/master/examples/main.go)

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

#### [Window](https://github.com/go-vgo/robotgo/blob/master/examples/window/main.go)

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

`robotgo-mcp` exposes RobotGo's computer-use actions as 17 MCP tools over stdio by default. An opt-in HTTP mode for remote access is documented below. Build it with the pure-Go backend. On Linux with X11, set `CGO_ENABLED=0` and use `-tags "purego,x11"`:

```sh
mkdir -p ~/bin
CGO_ENABLED=0 go build -tags purego -o ~/bin/robotgo-mcp ./cmd/robotgo-mcp
claude mcp add robotgo-dry -- ~/bin/robotgo-mcp --dry-run
claude mcp add robotgo -- ~/bin/robotgo-mcp --max-long-edge 1920
stop_file="${ROBOTGO_MCP_STOP:-${XDG_STATE_HOME:-$HOME/.local/state}/robotgo-mcp/STOP}"
mkdir -p "$(dirname "$stop_file")"
touch "$stop_file"  # emergency stop; remove the file to resume
```

`--dry-run` still performs startup self-checks, screenshots, and cursor reads, but suppresses mouse and keyboard input. Actions are still audited. The default audit log is `$XDG_STATE_HOME/robotgo-mcp/actions.jsonl`, or `~/.local/state/robotgo-mcp/actions.jsonl` when `XDG_STATE_HOME` is unset; Windows uses the user config directory's `robotgo-mcp/actions.jsonl`. The default stop file is `STOP` in that same directory.

Override paths with `--stop-file PATH` or `--audit-log PATH`, or set `ROBOTGO_MCP_STOP` and `ROBOTGO_MCP_AUDIT`. Command-line flags take precedence over environment variables. Audit records are appended; the `type` tool's text payload is not recorded. The audit directory is created with mode `0700` and the log file with mode `0600` on systems that support Unix permissions.

### Batch Actions

`robotgo-mcp` provides a `batch` tool to execute a sequence of deterministic actions in a single turn without round-trip screenshot overhead:

```json
{
  "actions_json": "[{\"action\":\"left_click\",\"coordinate\":[500,180]},{\"action\":\"type\",\"text\":\"hello world\"},{\"action\":\"key\",\"text\":\"enter\"},{\"action\":\"wait\",\"duration\":2},{\"action\":\"screenshot\"}]"
}
```

New clients should use `actions_json`, a JSON-encoded array. The server still accepts the legacy `actions` array, but a request must use exactly one of the two formats.

- **Execution Limits**:
  - Maximum **20 actions** per batch.
  - Maximum total `wait` duration of **30 seconds** across the batch.
  - `screenshot` and `zoom` can only appear as the **last action** in the batch (returns at most one image).
- **Strict Pre-validation**: The entire batch is validated before any action executes. If any action name is unknown or arguments are invalid, the entire batch is rejected with zero driver invocations.
- **Sequential Evaluation**: Actions execute sequentially. If an action fails (e.g., blocked by the protected window guard), subsequent actions are skipped with `Not executed: an earlier computer action in this turn failed.`, and the overall response is marked as `isError: true` with all item outcomes reported.

Filling a form takes two batches. The first batch fills every field and ends with a screenshot to check them; the second batch submits and ends with a screenshot. Do not put filling and submitting in one batch, because the check before submitting cannot be skipped. Click a confirmation dialog in the same batch as submit only after you have already seen that dialog in this task.

First batch, fill the fields and check them:

```json
{
  "actions_json": "[{\"action\":\"left_click\",\"coordinate\":[500,180]},{\"action\":\"type\",\"text\":\"Desk\"},{\"action\":\"left_click\",\"coordinate\":[500,260]},{\"action\":\"type\",\"text\":\"12\"},{\"action\":\"screenshot\"}]"
}
```

Second batch, submit after checking the screenshot:

```json
{
  "actions_json": "[{\"action\":\"left_click\",\"coordinate\":[640,420]},{\"action\":\"wait\",\"duration\":2},{\"action\":\"screenshot\"}]"
}
```

#### Spreadsheet cells

Two batch-only actions enter a spreadsheet without relying on where the cursor was left:

- `goto_cell` takes a `cell` address in A1 form (for example `H2` or `AZ200`; lowercase and `$H$2` are accepted and normalized; columns A-AZ, rows 1-200). It selects the cell using the keyboard only: `Esc`, `Ctrl+Home`, then the Right arrow for each column before the target and the Down arrow for each row before it. It sends keys to the foreground window, so make sure the spreadsheet is in front first. It is not guaranteed correct when the sheet has frozen panes (Ctrl+Home stops at the first cell below and right of the frozen area) or hidden rows/columns (arrow keys skip hidden cells); with Scroll Lock on, arrow keys scroll the sheet instead of moving the selection.
- `paste_block` takes `text` (up to 65536 bytes) and always pastes it through the clipboard, regardless of length, then restores the previous clipboard text. Tabs split columns and newlines split rows. After writing the clipboard, it reads the text back before sending Ctrl+V: if the clipboard cannot be read as text, holds non-text data (such as an image), or no longer contains the exact text (for example because another program took over the clipboard), it returns an error without sending the paste keys, without restoring the clipboard, and without falling back to typing; the error says the clipboard may have been taken over by another program and that one retry is possible. OK means the text was verified on the clipboard and the paste keys were sent; the tool cannot see the application's cells, so OK does not mean the paste took effect. Click the target spreadsheet cell first so the keyboard focus is on the grid, and check the screenshot after pasting.

To enter a table, select the top-left cell, then paste all rows as one block. To fix one cell, select it, then paste the value or formula. Do not rely on where the cursor was left by an earlier batch.

```json
{
  "actions_json": "[{\"action\":\"goto_cell\",\"cell\":\"A1\"},{\"action\":\"paste_block\",\"text\":\"a\\tb\\n1\\t2\"},{\"action\":\"screenshot\"}]"
}
```

### Long-Text Paste Input

When typing long strings, typing key by key can be slow and subject to IME, auto-numbering, or spell-checking interference in applications like Word/WPS.

- **Threshold**: Strings longer than `--paste-threshold` characters (measured in unicode runes, default `20`) are automatically written to the system clipboard and pasted using `Ctrl+V` (`Cmd+V` on macOS). After writing the clipboard, it reads the text back and requires the exact same text before sending `Ctrl+V`; if the readback fails, holds non-text data, or differs, it returns an error without sending the paste keys and without falling back to typing.
- **Non-Text Clipboard Preservation**: Supported on Windows, macOS (`osascript` + `pbpaste`), and Linux (Wayland `wl-paste`, X11 `xclip`, WSL `powershell.exe`, plus conservative fallback on X11 `xsel`; `tmux` and Termux are text-only). If the clipboard holds non-text data (such as a screenshot or copied files) without a text format, `type` leaves the clipboard untouched, records a `clipboard` audit entry (`clipboard: "preserved"`, `fallback: "type"`, `reason: "non_text"`), and falls back to character-by-character typing (`driver.Type`), still subject to `--type-settle` and the protected-window guard. Empty clipboards and clipboards containing text (including rich content that also has an image format) continue to use paste and restore — except on X11 hosts with only `xsel` installed (without `xclip`), where `xsel` cannot distinguish an empty clipboard from a non-text one, so an empty clipboard also falls back to character-by-character typing with audit `reason: "non_text"` (installing `xclip` restores exact empty-vs-non-text detection). Note: macOS and Linux non-text clipboard detection has only been verified with unit tests and cross-compilation, not on a real macOS host or live Linux clipboard backends.
- **Clipboard Restoration & Audit**: When pasting, the previous clipboard text is read before pasting and restored after approximately 150ms. If reading the original clipboard or restoring it fails, a `clipboard` audit entry is recorded with `clipboard: "not restored"` and `reason` (`"read_failed"` or `"restore_failed"`). If the post-write readback fails or differs, the audit records `clipboard: "not restored"` with `reason` `"readback_failed"`, `"readback_non_text"`, or `"readback_mismatch"`, and the action returns an error without sending paste keys. Note that user clipboard changes during this 150ms window may be overwritten.
- **Failure Safety**: Once clipboard write or paste is attempted, if the write fails, the post-write readback fails or differs, or paste keys fail, an error is returned and `type` does **not** fall back to character-by-character typing to prevent duplicate inputs.
- **Disabling**: Set `--paste-threshold 0` to disable clipboard paste and type all text character-by-character.

### Settle Delays and Control Keys in `type`

- **Focus-to-Type Settle (`--type-settle`)**: After a focus-changing action (clicks, drags, mouse-up, `key`, `hold_key`), `robotgo-mcp` waits for the remaining `--type-settle` window (default `80ms`, `0` disables) before executing a subsequent `type` action. The settle wait runs before the protected-window check so a window focus switch that lands during settle is still caught.
- **Input-to-Screenshot Settle (`--screenshot-settle`)**: `screenshot` and `zoom` wait until at least `--screenshot-settle` (default `500ms`, `0` disables) has passed since the last input action (clicks, drags, mouse button down/up, keys, typing, pasting, scrolling), so that a window switch shows in the image. Time that has already passed counts, including a `wait` in the same `batch`; a screenshot with no input before it is taken at once, and moving the mouse does not count as input. The server does not check that the window has finished switching, so for a slower machine raise the value, or add a `wait` before the screenshot:
  ```bash
  robotgo-mcp --screenshot-settle 800ms
  ```
- **Click-to-Click Settle (`--click-settle`)**: A click (left, right, middle, double or triple) or a drag waits until at least `--click-settle` (default `300ms`, `0` disables) has passed since the last click, because a click sent while a dropdown is still closing is lost. Time that has already passed counts, including a `wait` in the same `batch`; the first click is sent at once, and the pauses inside a double or triple click do not change. The server does not check whether the click was on a dropdown, so for a slower machine raise the value:
  ```bash
  robotgo-mcp --click-settle 500ms
  ```
- **Windows Pure-Go Control Keys (`\t`, `\n`, `\r`, `\r\n`)**: On the Windows pure-Go backend (`-tags win` / `-tags purego`), `Type` / `InputType` / `PostType` dispatch `\t` as `VK_TAB` and `\n`, `\r`, or `\r\n` (folded into one Enter) as `VK_RETURN`, followed by `pub.ControlKeySleep` ms settle (default `80`, values `<= 0` fall back to `pub.KeySleep`). **Warning**: because `\n` now sends a real `VK_RETURN` keypress rather than a Unicode character event, `type("x\n")` in a single-line input or dialog (such as a Save As dialog) will press Enter and submit the dialog.

### Protected Windows Guard

By default, `robotgo-mcp` protects against accidental keystrokes into windows hosting developer or administrative sessions. Each time `key`, `type`, or `hold_key` is about to execute, the server checks the title of the currently focused foreground window. If the title contains any protected substring (case-insensitive substring match), the keyboard action is refused, preventing automated keystrokes from closing developer tools or injecting unintended commands:

- **Default protected window list**: `Visual Studio Code`, `PowerShell`, `Command Prompt`, `命令提示符`, `cmd.exe`, `Windows Terminal`, `Remote Desktop`, `远程桌面连接`, `PuTTY`, `MobaXterm`, `WindTerm`.
- **Customizing the list**: Use `--protected-windows` with a comma-separated list of substrings to override the default list:
  ```sh
  robotgo-mcp --protected-windows "Visual Studio Code,PowerShell,MyApp"
  ```
- **Disabling the guard**: Pass an empty value `--protected-windows=` to disable the guard. When disabled, a warning is printed to stderr at startup.
- **When an action is refused**: The model receives a refusal error naming the matched entry (without exposing the full window title) and instructing it to focus the target window first:
  ```text
  cuse: keyboard input refused: the focused window is protected (matched "Visual Studio Code"); click the target window first, then retry
  ```
Non-keyboard actions (`left_click`, `mouse_move`, `scroll`, etc.) are never blocked, allowing the agent to click target application windows to bring them into focus before typing. If the platform cannot determine the window title (empty string), the action is allowed and an audit record with `focus: unknown` is recorded.

The guard only covers windows on the list. Keys sent while any other window has focus go to that window, so click the target window before typing in it. This also applies after the user replies: focus is then usually in their chat window, even if a screenshot still shows the target application in front.

### HTTP mode (remote)

HTTP mode listens on loopback only. `--transport` defaults to `stdio`; use `--transport http` to enable HTTP. `--addr` overrides `ROBOTGO_MCP_ADDR`, which defaults to `127.0.0.1:7788`. Non-loopback addresses are rejected. `ROBOTGO_MCP_TOKEN` must be set to at least 32 bytes in the server process environment; there is no token command-line flag, and the token is not logged.

Requests with an `Origin` header are rejected, so browser clients cannot connect by design. If you use `left_mouse_down`, pair it with `left_mouse_up`: held buttons are released when the process exits, not when an HTTP session ends.

#### Remote Windows setup

This setup assumes the Windows machine is a computer you use every day: you stay signed in, and the server runs in your signed-in desktop session. Windows opens a reverse SSH tunnel to the machine where you run Claude Code (called the host below). The server and the client both use loopback addresses only.

> **Risk:** the agent can only operate an unlocked desktop, so while the server is running, anyone with physical access to the Windows machine can use it too. When you are not using it, stop the server with Ctrl+C and lock the screen with Win+L.

1. On the host, from the robotgo repository root, build the Windows binary and generate a token. Run these in your own terminal, not in a Claude Code `!` prompt, so the token does not end up in a transcript:

   ```sh
   CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags purego -o robotgo-mcp.exe ./cmd/robotgo-mcp
   export ROBOTGO_MCP_TOKEN="$(openssl rand -hex 32)"
   printf '%s\n' "$ROBOTGO_MCP_TOKEN"  # copy it once; start Claude Code from this same shell later
   ```

   For Windows on ARM, use `GOARCH=arm64`.

2. Copy `robotgo-mcp.exe` to `%USERPROFILE%\bin` on Windows, for example from PowerShell on Windows:

   ```powershell
   New-Item -ItemType Directory -Force "$env:USERPROFILE\bin" | Out-Null
   scp <user>@<host>:<path-to-robotgo>/robotgo-mcp.exe "$env:USERPROFILE\bin\"
   ```

3. Keep the Windows desktop usable while the agent works. In Settings, set "If you've been away, when should Windows require you to sign in again" to Never, turn off the screen saver (or clear "On resume, display logon screen"), turn off Dynamic lock, and set sleep to Never. A locked or sleeping machine cannot be operated, and sleep also drops the tunnel.

4. Start the server in a PowerShell window opened on the signed-in desktop. Do not start it over SSH: processes started by SSH run in session 0, which has no desktop. Paste the token at the prompt; it is not echoed and not saved in PowerShell history:

   ```powershell
   $env:ROBOTGO_MCP_TOKEN = [System.Net.NetworkCredential]::new('', (Read-Host 'ROBOTGO_MCP_TOKEN' -AsSecureString)).Password
   & "$env:USERPROFILE\bin\robotgo-mcp.exe" --transport http --addr 127.0.0.1:7788
   ```

   Keep this window open; closing it or pressing Ctrl+C stops the server. On Windows the stop file is `%APPDATA%\robotgo-mcp\STOP` and the audit log is `%APPDATA%\robotgo-mcp\actions.jsonl`:

   ```powershell
   New-Item -ItemType File -Force "$env:APPDATA\robotgo-mcp\STOP"  # emergency stop
   Remove-Item "$env:APPDATA\robotgo-mcp\STOP"  # resume
   ```

5. Open the reverse tunnel from a second PowerShell window on Windows:

   ```powershell
   ssh -N -o ExitOnForwardFailure=yes -o ServerAliveInterval=30 -R 127.0.0.1:7788:127.0.0.1:7788 <user>@<host>
   ```

   This makes `127.0.0.1:7788` on the host reach the server. If Claude Code runs where the host's loopback is not reachable (for example inside a container), connecting the remaining hops is up to you. The requirement is that Claude Code can open `http://127.0.0.1:7788/mcp` on its own loopback. Do not point the client at a LAN or bridge address such as `172.17.0.1` instead: the server rejects non-loopback `Host` headers with 403. Prefer loopback listeners on every hop; a hop that listens on a non-loopback address exposes the port to that network and leaves the token as the only gate.

6. Configure Claude Code on the host in `.mcp.json`:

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

   Start Claude Code from the shell where you exported `ROBOTGO_MCP_TOKEN` in step 1 and approve the `robotgo-remote` project server when asked; until then, `claude mcp list` shows it as `Pending approval`. Then check:

   ```sh
   claude mcp list
   ```

   `robotgo-remote` should show `Connected`. If it does not, read the last lines of the audit log on Windows with `Get-Content "$env:APPDATA\robotgo-mcp\actions.jsonl" -Tail 3`. `"reason":"auth"` means the token did not arrive, for example because `ROBOTGO_MCP_TOKEN` is not set in the shell that started Claude Code. `"reason":"host"` means the client used a non-loopback address. No new line means the request did not reach the server, so check the tunnel.

The `${ROBOTGO_MCP_TOKEN}` header expansion follows Claude Code's documented `${VAR}` syntax but has not yet been confirmed end to end with this setup.

### Dedicated Ego Space (Windows HTTP, no configuration file)

Start RobotGo with `--ego`:

```powershell
.\robotgo-mcp.exe --transport http --addr 127.0.0.1:7788 --ego
```

Run Ego Lite and RobotGo in the same signed-in Windows account. The server uses the native `ego-browser.exe` on `PATH` (or the trusted absolute path in `ROBOTGO_EGO_CLI`). Starting RobotGo or listing MCP tools does not launch Ego Lite. The first accepted `ego_*` call invokes the Ego CLI, which can start Ego Lite on demand. That call creates the dedicated Space on first use or verifies the saved Space within the same Windows boot. No page, Space, tab, or control authorization file is required. The existing bearer token, STOP and audit settings still apply; `--ego` cannot be combined with `--dry-run`.

- `ego_tabs` lists tabs. For HTTP(S), the displayed URL contains only the origin and path (no credentials, query, or fragment). `chrome://newtab/` is shown as-is; other URLs are omitted. Use `ego_open` with `tab: "p1"` and an HTTP(S) `url` to load the default new tab; it will not overwrite an existing web page. To add a blank managed tab to the same Space, call `ego_new_tab` with `{}`. Use the returned `tab` label (for example `p7`; do not guess) with `ego_navigate`, `ego_read`, or other targeted tools. Listing an unmanaged tab does not authorize using it. If creation is unconfirmed, do not repeat it. The write lock is shared across tabs. No close tool is exposed: closing the last tab removes the Space in the tested Ego Lite version, which prevents reuse.
- `ego_read` and `ego_screenshot` take `tab`. Read returns bounded text and visible controls as `[id, tag, label, type]`; `type` is set for inputs and buttons. If the page embeds visible frames (`iframe` or `frame`), the read, also inside `ego_batch`, adds `unread_frames`, for example `"unread_frames":"1 embedded frame(s) on this page were not read; their content is missing from text and controls."`; frames nested inside those are not counted. `frame_urls` lists the addresses of up to 3 of them that are on the same site and have no query. Links without an ID are only counted, in `links_note`; to get addresses, pass the optional `find`, for example `{"tab":"p1","find":"Annual report"}`: it returns up to 10 visible links whose text contains it as `"links":[["Annual report","https://example.com/reports"]]`, instead of the page text and controls. Open either address with `ego_navigate`, then read the new page without `find`. Positions in an `ego_screenshot` image are inside the page, so do not use them for desktop clicks; take a desktop `screenshot` first. `ego_scroll` takes `tab` and `direction` (`up` or `down`).
- `ego_click` takes `tab` and `element` (a live DOM ID for a button of `type=button`, `<button>` or `<input>`; see `button=<label>` below for one without an ID); `ego_fill` also takes `text` (up to 2,048 UTF-8 bytes) and works only on a textarea or a `text`/`search` input; text with line breaks needs a textarea. No arbitrary scripts, selectors, raw CDP, or access to other Spaces. Confirm with the user before actions that send or submit data; a page's own handlers can have side effects.

- A button without a DOM ID is listed by `ego_read` as `button=<label>`, for example `["button=Search","INPUT","Search","button"]`; pass that text as `element` to `ego_click` or to a `click` in `ego_batch`, for example `{"tab":"p1","actions_json":"[{\"action\":\"fill\",\"element\":\"startDate\",\"text\":\"2026-01-05\"},{\"action\":\"click\",\"element\":\"button=Search\"}]"}`, then `ego_read` for the results. The label must match in full. A label that is shared by two visible buttons, is empty or is over 72 characters is not listed and is refused. A read lists at most 12 controls, those with an ID first. `fill` still needs an ID.
- `ego_batch` takes one managed `tab` label and `actions_json`, a JSON array encoded as a string. For example: `{"tab":"p1","actions_json":"[{\"action\":\"fill\",\"element\":\"query\",\"text\":\"Desk\"},{\"action\":\"click\",\"element\":\"apply\"},{\"action\":\"read\"}]"}`. It accepts 1–12 `fill`, `click` or `read` actions, validates all parameters first, and runs in order on one document. Use `ego_navigate` separately. The same confirmation requirement applies to actions that send or submit data.
- The batch receipt's `completed` counts confirmed actions at the start of the list. `reads` contains one-based `step` indices; `data: null` means the observation was omitted to fit the output limit. On failure, `step_state` describes the next step: `not_started`, `denied`, or `unknown`. Later steps do not run. An unconfirmed write keeps the write lock. If a timeout or bridge failure prevents a receipt, the completed count is unavailable. Nothing is rolled back or replayed.
- A top-level `denied` with `reason: "timeout_before_write"` and no batch receipt means the timeout revoked this batch's first-write permit. No `fill` or `click` was dispatched; preceding reads may have run. After local audit and removal of this batch's pending marker, a new write is allowed. A missing receipt or a late `ok` alone is never grounds to unlock or replay.
- `stop_reason: "route_changed"` means the batch confirmed a click and then saw a same-document route change, or the same tab loading a new page of the same site, as a search button that submits a form does. A click that leads to another site, or to a replaced tab, is still `outcome_unknown` and keeps the write lock. `ok` for a click means that it was made, not that the site accepted what it sent. The click counts toward `completed`. If actions remain, the batch returns `denied` with `step_state: "not_started"`; if the click was last, it returns `ok`. Read the new route with a separate `ego_read` before deciding what to do next. Do not replay the confirmed click.

Private state is stored in `%APPDATA%\robotgo-mcp-ego-space`. `ego_tabs` reuses the saved Space when its identity matches. If Ego confirms that the saved dedicated or temporary Space ID is missing, the call can create one isolated temporary Space and return `space_mode: "temporary"`. After a RobotGo restart, call `ego_tabs` before using a saved temporary Space. The original state is left untouched; a replaced temporary identity and its pending marker, if any, are archived. No browser write is replayed across Spaces. For an unconfirmed temporary creation, `ego_tabs` can recover the already-created Space only if it verifies the saved random name, unique agent-owned ID, and readable tabs. It does not retry creation. A read-only call that fails because its deadline expired (the 20-second limit, or the caller's earlier deadline) returns `reason: "timeout"`; you may call it again. If `ego_tabs` had already created a replacement temporary Space in that call, it returns `reason: "space_replaced_retry"`: call `ego_tabs` again, which lists that Space without creating another while it still exists. If the second call also fails, stop and check Ego. After Ego alone restarts it may give the original dedicated Space ID to a new temporary Space; that is accepted when the ID was absent and the random name and agent ownership verify. If Ego gave a saved ID to another Space and the saved random name is nowhere in the registry, the saved Space counts as missing; the other Space is never opened. If that name now appears under another ID, the call is still refused. A changed boot, identity mismatch, or unreadable or malformed registry does not trigger fallback; desktop tools remain available. An unconfirmed write keeps a durable write lock on that Space; do not retry it, clear the lock by deleting state, or repeat it via a desktop tool. To write again, the user first checks the page, then closes that Space in Ego; the next `ego_tabs` creates a new temporary Space, and the unconfirmed write is not replayed there. Moving state files by hand is only for the `boot_changed` reset below. To return to desktop-only mode, stop the server and omit `--ego` on restart.

A `denied` result carries a fixed `reason` and, where there is something to do next, a `hint`. Reasons such as `tab_not_web`, `tab_unavailable`, `tab_occupied`, `element_unavailable`, `page_changed` and `space_absent` mean a precondition was not met and no action was dispatched; `arguments` means the parameters are invalid, for example an `ego_batch` action other than `fill`, `click` or `read`; they are checked before anything is dispatched, so correct them and call again, for example `{"hint":"The arguments are invalid. Nothing was sent, and this is not a permission refusal: correct them and call again. ego_batch takes 1 to 12 actions, only these three: fill (element, text), click (element) and read (no other fields). element is a control name copied exactly from the first column of ego_read, never a CSS selector; a button without an ID is named button=\u003clabel\u003e.","reason":"arguments","status":"denied"}`; `stopped` means the STOP file is active; `page_busy` means the page did not answer within 3 seconds before any action was sent, usually because it is running a script, so nothing was dispatched, no write lock is set, and you can call again after a few seconds (`ego_tabs` still works), for example `{"hint":"The page is running a script and is not responding. Nothing was sent. Wait a few seconds and call again; ego_tabs still works.","reason":"page_busy","space_mode":"temporary","status":"denied"}`; `page_load_failed` means the browser shows its own error page, for example because the site cannot be reached: after `ego_open` or `ego_navigate` the load was tried and failed, no write lock is kept, and you can use `ego_navigate` with another address, or the same one later; any other call on such a tab is refused with the same reason before anything is dispatched, for example `{"hint":"The page did not load: the tab shows the browser's error page, so reading it again will not help. Writes are not locked by this. Use ego_navigate to try another address, or this one again later.","reason":"page_load_failed","space_mode":"temporary","status":"denied"}`. If the browser gives no clear failure mark, for example on a timeout, a navigation is still `outcome_unknown` and keeps the write lock; `browser_or_guard` is an unclassified failure. `boot_changed` means Windows restarted since the Space was saved. To reset: stop the server, check whether any unconfirmed write took effect, move `space*.json`, `ego-write-pending` and `ego-temporary-write-pending` (those that exist) out of `%APPDATA%\robotgo-mcp-ego-space` into a backup folder, keep `native-jobs.jsonl`, and start the server again.

`reason: "space_unavailable"` means RobotGo's own state check refused the call, so nothing reached a page. After `creation_unconfirmed`, `audit_failed` or `state_write_failed`, a replacement Space may already have been created in Ego; with any other code, nothing was created or replaced. It carries a fixed `detail` naming the check, for example `{"detail":"primary_unconfirmed","reason":"space_unavailable","status":"denied"}`, and the same code is written to the audit log as `{"ts":"2026-12-06T15:42:44Z","kind":"ego_action","fields":{"control":"primary_unconfirmed","duration_ms":3,"operation":"temporary_tabs","phase":"refused"}}`. `detail` is not the bridge `reason` `space_absent` above. Codes: `space_absent` (Ego no longer holds the saved Space; call `ego_tabs`, which can create a replacement); `cli_missing` (the Ego program found at startup could not be launched because it is gone, for example after Ego was updated or moved; restart robotgo-mcp, or set `ROBOTGO_EGO_CLI` to the new path); `cli_start_failed` (the program is there but could not be started, for example access denied); `verify_exit` (the bridge started but did not exit cleanly or ran out of time; check that Ego is running, then call `ego_tabs` again); `verify_failed` (the bridge ran but Ego did not confirm whether the saved Space exists, so it is not replaced; check that Ego is running, then call `ego_tabs` again); `state_missing`, `state_invalid`, `state_unreadable` (a saved identity file is missing, malformed, or cannot be opened); `identity_incomplete` (the saved Space has no confirmed ID); `retire_refused`, `primary_unconfirmed` (the saved identities cannot be confirmed well enough to replace the temporary Space); `unresolved_state` (an earlier creation or write marker is unresolved); `guard_blocked` (the guard or audit log refused the step); `creation_unconfirmed` (a creation was started but not confirmed, and is not retried); `audit_failed` (the audit write failed after creation); `state_write_failed` (the state directory could not be written); `other`. Only `boot_changed` has a reset procedure above; for any other code, stop, check Ego and the audit log, and report the code.

Time limits: `ego_open` and `ego_navigate`, which wait for a page to load, get 50 seconds; every other dedicated-Space call gets 20 seconds. Creating or recovering a Space (for example a cold Ego start) has its own 30 seconds and does not shorten the call that follows. The longest a single call can take is therefore 80 seconds for a cold start plus a navigation, 50 seconds for a cold start plus any other write, and 100 seconds for `ego_tabs` that rebuilds a vanished Space after its first run; give your MCP client a tool timeout above that. The bridge's own `page.goto` timeout is 40 seconds. Stopping with a STOP file takes effect at the next check, so it can take up to one limit to be seen. A call that outlasts its limit is unchanged: a write returns `outcome_unknown` and keeps the write lock, for example `{"hint":"The write may or may not have happened. Do not repeat it. Further writes stay locked; reads still work. To write again, the user can close this Space in Ego, then call ego_tabs for a new temporary Space.","space_mode":"temporary","status":"outcome_unknown"}`, and a read returns `denied` with `reason: "timeout"`.

A denied `ego_batch` reports the same `reason` and `hint` for the step that stopped it; `batch.completed` counts the steps already done. A batch stopped by `stop_reason: "route_changed"` has no `reason`.

Stage timing: every run of the bridge script writes one extra audit row. A dedicated-Space call has one run, or two when `ego_tabs` rebuilds a vanished Space, and those rows follow the call's own final row; creating, checking or recovering the Space is a run of its own (`operation` is `create`, `verify` or `recover`) whose row is written as soon as that run ends. A fixed-binding read has one run; a fixed-binding write has three, numbered by `run`: 1 checks the bound page, 2 performs the action, 3 reads the page back, so three rows for one write are not retries. For example `{"ts":"2026-12-07T06:15:21Z","kind":"ego_action","fields":{"control":"","duration_ms":4068,"end":"done","marks":8,"operation":"temporary_navigate","phase":"stages","run":1,"stages":"prepare=166,launch=240,claim=3,check_stop=1,find_space=21,list_tabs=2,check_tab=2,action=3560,verify=14,report=60","stuck":""}}` (illustrative numbers). `run` counts the runs of one call from 1; `end` is `done`, `timeout`, `canceled`, `output_limit`, `exit_error` or `record_error`; `marks` is how many stage marks the script reported; `stuck` is the stage in progress when `end` is not `done` (`no_marks` if the script reported none). Marks the script writes after a timeout or cancellation has killed the Ego CLI are not counted in `stuck` or `stages`; `marks` still counts every valid mark received, and `late_marks` is how many were dropped for that reason (no `late_marks` field means 0). `stages` lists `name=milliseconds` in order, and a stage lasts until the next one starts. A run that did not finish still shows where it stopped, because marks are appended to a file (`stages.log` in the run's private directory, read once after the process ends, at most 2 KiB and 48 marks) rather than to the output, which a killed Ego CLI loses; this file is independent of the 16 KiB limit on the output. The marks never decide a result, and a failed audit write for this row changes nothing the caller sees. The stages: `prepare` (building the request and its private directory), `launch` (starting the Ego CLI until the script's first mark), `claim` (taking the request), `check_stop` (reading the STOP file), `check_owner` (checking that Ego still lists the Space as agent-owned), `find_space` (looking the Space up), `list_tabs` (listing its tabs), `check_tab` (re-checking the tab and document), `pin_document` (pinning the page's document), `create_space` (asking Ego to create the Space), `action` (the browser step itself: navigation, read, click, fill, scroll, screenshot or new tab), `verify` (confirming the result afterwards) and `report` (building and printing the result, until the process exits, so the time from the script's end to the process's end is in this stage). To split a row: `dict((n, int(ms)) for n, ms in (p.split("=") for p in stages.split(",") if "=" in p))`.

### Native Ego scripts (opt-in, Windows HTTP)

Native scripts run with the Windows account's full permissions. Use only with a
trusted script operator on loopback. They are not sandboxed. Use a separate Ego
TaskSpace rather than the fixed bridge's Dedicated Space, and confirm before
sending, uploading, or submitting anything.

1. Provision a separate local fixed volume (for example, a fixed-size test VHD
   formatted NTFS) with capacity between 64 MiB and 10 GiB and at least 8 MiB free.
   Set `ROBOTGO_EGO_SCRIPT_WORKSPACE` to a new subdirectory path on it, such as
   `V:\robotgo-native`. The service creates the directory with a private ACL;
   an existing directory must already have the expected ACL. The bounded volume
   limits workspace writes, not anything the account can write elsewhere.
2. Supply `ROBOTGO_EGO_SCRIPT_TOKEN` (at least 32 bytes, distinct from
   `ROBOTGO_MCP_TOKEN`) through the service environment. Start:

   ```powershell
   .\robotgo-mcp.exe --transport http --addr 127.0.0.1:7788 --ego --ego-script
   ```

On **first setup only**, if this installation has never accepted a native
script job, add `--init-ego-script-journal` to the startup command. The program
creates `%APPDATA%\robotgo-mcp-ego-space\native-jobs.jsonl` and starts serving.
Remove the flag on subsequent starts. If you already created the journal
manually, use the regular startup command above. The flag never overwrites an
existing journal; a regular start does not silently recreate a missing one.
Do not use the flag to replace a lost journal or clear an unconfirmed job.
To start over when the journal is full, use `ego-script-journal rotate` (see
below).

Both credentials use `http://127.0.0.1:7788/mcp`. Each connection has one bearer:
the desktop bearer sees existing tools including `ego_batch`; the script bearer
sees only the four tools below. To use both sets, configure two authenticated MCP
connections to the same URL, not two servers or ports.

- `ego_script_start`: `request_id`, UTF-8 ESM `source` (up to 64 KiB), optional
  `timeout_seconds` (default 120, range 1–600). Save the key before sending and
  reuse it for retries. There is one slot, no queue and no automatic replay.
  Signal failure with `throw`. If the script calls `process.exit` before it has
  finished loading (including from its own callbacks while a top-level `await`
  is pending), the task is `failed` and RobotGo appends a line to `stderr`. After
  the script has returned, a non-zero exit is `outcome_unknown` and holds the slot
  until offline recovery; a zero exit is `succeeded`. Ending the process another
  way (`process.kill`, `process.reallyExit` before the script returns or with a
  non-zero code after it, or a crash) is `outcome_unknown`.
- `ego_script_status`: `job_id`. Poll for state and terminal output. Exit code
  and output may be unavailable; a server restart retains the journal, not
  the in-memory result. Up to 64 KiB each of stdout and stderr is captured.
- `ego_script_cancel`: `job_id`. Requests an end to waiting for that task;
  does not attest that the script or browser actions stopped. STOP blocks all
  HTTP requests and is also checked internally while the CLI is running.
- `ego_script_artifact`: `job_id`, integer `artifact_id` from status, and byte
  `offset` (start at 0). Scripts write top-level files under
  `globalThis.ROBOTGO_ARTIFACT_DIR`. The service snapshots up to 16 stable
  regular files, up to 32 MiB total. Decode `data_base64` in each chunk, advance
  with `next_offset` until `eof`, and compare the returned size and SHA-256.

To submit a script **file** instead of pasting its source into
`ego_script_start`, use the client subcommand `robotgo-mcp ego-run` on the
machine that reaches the MCP URL (for example through the 7788 tunnel). It
reads the file, starts the task, polls until it ends and prints the result,
so a large source is never copied by hand:

```sh
CGO_ENABLED=0 go build -tags x11 -o robotgo-mcp ./cmd/robotgo-mcp
export ROBOTGO_EGO_SCRIPT_TOKEN=...   # the script bearer; never on the command line
./robotgo-mcp ego-run --request-id mail-probe-1 out/probe-1.mjs
```

- The bearer is read only from `ROBOTGO_EGO_SCRIPT_TOKEN` and sent only in the
  `Authorization` header. `--url` defaults to `http://127.0.0.1:7788/mcp`;
  `-` reads the source from stdin; `--timeout-seconds` is passed through.
- Before starting it prints `request_id=<id>` on stderr (generated when
  `--request-id` is omitted). Rerun with the same `--request-id` to read the
  same task again; never use a new id for the same operation.
- stdout: `state=<state> exit_code=<n|unknown> request_id=<id> job_id=<id>`,
  one `artifact <id> <name> <size> bytes sha256=<hex>` line per artifact, then
  `--- stdout ---` and `--- stderr ---` with the task output.
- Exit code: 0 succeeded; 1 failed or not started; 2 nothing was sent (bad
  arguments, source over 64 KiB, no token, endpoint unreachable or 401);
  3 outcome unknown, including Ctrl-C, which only stops waiting and never
  cancels the task.
- A webmail source whose PARAMS block sets `action` to `send` is refused
  unless `--confirmed` is given. Add it only after the user confirmed the send.

To fill and submit the webmail template (`docs/ego-webmail/webmail.mjs`, built
into the binary) in one step, use `robotgo-mcp webmail`. It packs the template
the way `docs/ego-webmail/pack.mjs` does, submits each source as `ego-run`
would, and prints only the final state and the template's `M3X8_RESULT` line:

```sh
./robotgo-mcp webmail probe --space 18 --request-id mail-probe-1
./robotgo-mcp webmail compose --space 18 --subject-file s.txt --body-file b.txt \
  --attach guide.md --attach notes.md --request-id mail-compose-1
./robotgo-mcp webmail send --confirmed --space 18 --subject-file s.txt \
  --body-file b.txt --attach guide.md --attach notes.md --request-id mail-send-1
```

- Options: `--space` (required), `--subject-file` and `--body-file` (one
  trailing newline is dropped), repeatable `--attach`, `--site`, `--tab`, and
  `--request-id`, `--timeout-seconds`, `--url` as for `ego-run`. `probe` takes
  no text. `probe` and `send` pack only the attachment names; the files are not
  read. `probe` reports only the attachments named with `--attach`, so without
  them its `attachments` list is always empty: that does not mean an upload was
  lost. `send` must list all of them.
- `send` is refused, and nothing is sent, unless `--confirmed` is given. Add it
  only after the user confirmed the send.
- Compose attachments that do not fit in one 64 KiB source are split across
  several sources, run in order. Before anything is sent, stderr shows
  `robotgo-mcp webmail: request_id=<id> sources=<n>`; source `i` runs as
  `<id>-<i>`. Rerun with the same `--request-id` and the same inputs to read the
  same tasks again; changed text or attachments are a new operation.
- stdout, per source: the `state=<state> exit_code=<n|unknown>
  request_id=<id>-<i> job_id=<id>` line, then the `M3X8_RESULT {json}` line. If
  the task did not succeed or printed no result, the whole `ego-run` output is
  shown instead. It stops at the first source that failed or returned
  `"ok":false`.
- Exit code: 0 every result is `"ok":true`; 1 a task failed or a result is
  `"ok":false`; 2 nothing was sent (bad arguments, an unreadable or too large
  attachment, `send` without `--confirmed`, no token, endpoint unreachable or
  401); 3 outcome unknown, including Ctrl-C.

Every successful `ego_script_start`, `ego_script_status` and `ego_script_cancel`
response includes a boolean `slot_held`: whether this task still blocks a new
key. It is `true` for `starting`, `running` and `stopping` (a cancel receipt is
not a release), `false` for `not_started`, `succeeded` and `failed`, and `true`
for `outcome_unknown` until startup or administrator recovery releases that
task's fence; after release it is `false` while the state stays
`outcome_unknown`. For example, `{"state":"stopping","slot_held":true}` means
wait and poll status; `{"state":"outcome_unknown","slot_held":true}` means the
slot stays blocked until recovery. `false` does not mean a new key will be
admitted: another task, the 256-admission cap, readiness or a journal fault can
still refuse it.

A `not_started` result also carries `not_started_reason`, a fixed word that is
never a path or an error text: `cli_missing` (the Ego program found at startup
is gone; restart robotgo-mcp, or set `ROBOTGO_EGO_CLI`), `cli_start_failed`
(the program is there but could not be started), `invalid_path` (the program or
task directory is not an absolute local path) or `canceled` (the task was
cancelled or timed out before launch). The `ego-run` and `webmail` result line
adds `not_started_reason=<word>`, for example
`state=not_started exit_code=unknown request_id=k1 job_id=j1 not_started_reason=cli_missing`.

Results and artifact snapshots are held in memory for 30 minutes after a task
finishes, and are lost when the process restarts. `--ego-script-result-ttl`
changes that time (1m to 24h, Go duration syntax; requires `--ego-script`), and
`result_expires_at` in the status response shows it for each task. Past the
first 30 minutes, artifacts are kept on a best-effort basis: when stored
artifacts would block a new task, the oldest of those results lose their
artifacts. Their `stdout` and `stderr` remain, and status reports
`artifacts_evicted: true`.

The journal caps admissions at 256; it never evicts an
unresolved task. Do not replay an `outcome_unknown` job, make a new key for the
same operation, or delete the journal to clear the fence. There is no online
reset; omit `--ego-script` if the script service cannot safely admit more
tasks.

When the journal is full, every new key is refused with `native script refused:
job log full (256 entries); stop the service, then run: robotgo-mcp.exe
ego-script-journal rotate`, even though no task holds the slot. A task that
really holds the slot still gets `native script slot unavailable`. Other
refusals name their cause and mean nothing ran and no job was recorded:
`native script refused: workspace free space too low (free <n> MiB, required 8
MiB)`, `native script refused: cannot read workspace free space`, `native script
refused: stop file present` and `native script refused: stop file state
unreadable`. Fix the cause and send the same request again. Rotate the journal
offline: stop RobotGo, then run under the same Windows account (administrator
rights are not needed):

```powershell
.\robotgo-mcp.exe ego-script-journal rotate
```

It refuses while RobotGo is running and while any task still fences the slot;
recover those tasks first, as described below. Otherwise it renames the journal
to `native-jobs.<UTC time>.jsonl` in the same directory (it never deletes it),
starts a new `native-jobs.jsonl` that lists every old request key, and prints
one line, for example `robotgo-mcp: native-jobs.jsonl archived
native-jobs.20261209T120000Z.jsonl, retired 256 request keys`. Then start
RobotGo with the regular command, without `--init-ego-script-journal`.

From then on an old request key is refused with `native script request ID was
used before a journal rotation; ...`. Nothing runs, and the earlier task can no
longer be read: check whether it took effect before running the operation again
under a new key. If a rotation is interrupted, RobotGo refuses to start, and
`--init-ego-script-journal` is refused too, until you run the same command
again; it finishes the rotation without losing a key. Older binaries refuse to
start on a rotated journal. Keys from a journal that was replaced by hand are
not protected.

Leftover run directories. Each native script runs in its own directory
`ego-<32 hex digits>` under `ROBOTGO_EGO_SCRIPT_WORKSPACE`, holding `user.mjs`,
`run.mjs`, `artifacts\` and, once the run ended normally, `result`. RobotGo
deletes the directory when the run ends, except after `outcome_unknown`. When a
delete fails, stderr gets one line, for example `robotgo-mcp:
ego_script_cleanup_failed dir="ego-..." reason=...` (directory name and cause,
no path). Before that delete RobotGo writes an empty file `cleanup-ok` into the
directory; it marks a run that ended with a known result. The marker is a
bookkeeping flag, not a security boundary.

On startup RobotGo removes the directories that carry `cleanup-ok` and prints
one line: `robotgo-mcp: ego_script_workspace_scan removed=<n>
kept_unfinished=<n> kept_unfinished_bytes=<n> failed=<n>`. It never touches a
directory without the marker (an `outcome_unknown` run, an interrupted run, or
one left by an older version), anything whose name is not `ego-` plus 32
lowercase hex digits, or `native-jobs.jsonl` (that file lives in
`%APPDATA%\robotgo-mcp-ego-space`, not in the workspace). If RobotGo could not
write the marker (the volume was full), a finished directory is kept and
counted as unfinished.

To list the directories RobotGo kept (replace `V:\robotgo-native` with your
workspace; no output means none):

```powershell
Get-ChildItem 'V:\robotgo-native' -Directory | Where-Object { $_.Name -match '^ego-[0-9a-f]{32}$' -and -not (Test-Path -LiteralPath (Join-Path $_.FullName 'cleanup-ok')) } | Select-Object Name, CreationTime
```

An `outcome_unknown` directory is evidence for that job: do not delete it until
you have recovered the job (see below). Directories whose job is long recovered,
or that predate the current version, can be removed with
`Remove-Item -LiteralPath 'V:\robotgo-native\<name from the list>' -Recurse -Force`.
With RobotGo stopped, this removes every finished directory that still carries
the marker:

```powershell
Get-ChildItem 'V:\robotgo-native' -Directory | Where-Object { $_.Name -match '^ego-[0-9a-f]{32}$' -and (Test-Path -LiteralPath (Join-Path $_.FullName 'cleanup-ok')) } | Remove-Item -Recurse -Force
```

Never delete `native-jobs.jsonl` or any archived `native-jobs.<time>.jsonl`, and
never delete anything outside the workspace to free space.

On startup, Windows RobotGo checks the journal before accepting native scripts.
For new-format jobs, RobotGo records and flushes a launch-intent marker before
calling the Ego runner. If a valid journal has an unresolved new-format job
without that marker, RobotGo durably records `startup_recovery` and releases
its fence. The original job remains `outcome_unknown` and is not replayed.
A legacy admission or a recorded launch intent keeps the slot fenced; an empty
process snapshot or late receipt does not change that. Startup reports the job
ID, decision, and reason on stderr as `ego_script_startup_recovery`. Invalid
journals or failed recovery writes/flushes prevent native-script startup.
Older binaries do not support the new journal records.

On Windows, stop RobotGo and run `robotgo-mcp ego-script-recovery inspect --job-id <id>`
under the same Windows account. It reads the existing journal without starting
Ego or changing any state. `fences_slot=true` identifies an unresolved task
that blocks admission. A second line reports a Windows process snapshot:
`candidates_present`, `inconclusive` (scan failure or unverified candidate), or
`no_candidates_observed`. The last value does not prove that all Ego hosts
stopped. Inspection does not release the slot.

To recover offline without rebooting Windows, stop RobotGo and fully exit Ego.
Do not relaunch either until recovery completes. In elevated PowerShell under the
same Windows account, run (replace the job ID and reason):

```powershell
.\robotgo-mcp.exe ego-script-recovery apply --job-id JOB_ID --effect-review read-only --reason 'Public read-only task; Ego fully exited' --confirm-ego-exited
```

Use `read-only` only for a known read-only task; use `verified` only after checking
any external effects in the affected system. Do not recover if those effects are
uncertain. The command checks elevation, holds the journal's exclusive write
handle, and refuses if the process scan finds a candidate or is inconclusive.
An empty scan is not proof of host exit: this is an administrator attestation
recorded in the journal, not an automatic host-exit verification. The record
releases the slot without changing the task's `outcome_unknown` or replaying it.
Use the updated binary when restarting the service; older versions cannot read
the recovery record. If a write or sync fails, keep the service stopped and do
not edit or replace the journal.

## Authors

- [The author is Evans](https://github.com/vcaesar)
- [Maintainers](https://github.com/orgs/go-vgo/people)

## Plans

- Better multiscreen support
- Update Window Handle

## Contributors

- See [contributors page](https://github.com/go-vgo/robotgo/graphs/contributors) for full list of contributors.
- See [Contribution Guidelines](https://github.com/go-vgo/robotgo/blob/master/CONTRIBUTING.md).

## License

Robotgo is primarily distributed under the terms of "the Apache License (Version 2.0)", with portions covered by various BSD-like licenses.

See [LICENSE-APACHE](http://www.apache.org/licenses/LICENSE-2.0), [LICENSE](https://github.com/go-vgo/robotgo/blob/master/LICENSE).
