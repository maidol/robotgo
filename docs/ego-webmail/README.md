# Ego 网页邮件模板（m3x8）

`webmail.mjs` 是一份交给 `ego_script` 运行的模板，在已登录的网页邮箱里做三件事：

- `probe`：读页面状态；
- `compose`：写草稿、传附件；
- `send`：发送前检查，然后点一次“发送”。

模板的输出只有布尔值、计数、长度、附件名和站点 id，不会带出页面文字、字段值、地址或账户名。使用规程见 `docs/ego-web-tasks.md` 第 4 节。

## 用法

整份 `webmail.mjs` 作为 `ego_script` 源码提交，**只改 PARAMS 块**：

```js
// === M3X8 PARAMS BEGIN ===
const PARAMS = { action: 'probe', spaceId: 18 };
// === M3X8 PARAMS END ===
```

结果只有一行：`M3X8_RESULT {json}`，出现在 `ego_script_status` 的 `stderr` 里。

| 键 | 默认值 | 说明 |
|---|---|---|
| `action` | `'probe'` | `probe`、`compose` 或 `send` |
| `spaceId` | —（必填） | TaskSpace 的 id；Space 的 `ownership` 必须是 `'agent'` |
| `tab` | `''` | tab 的 label；Space 里有多个 tab 时必填 |
| `site` | `'auto'` | `auto` 按域名匹配 `SITES`；也可以写站点 id 或 `'generic'` 强制指定 |
| `subject`、`body` | `''` | 纯文本，`body` 用 `\n` 分段 |
| `attachments` | `[]` | compose 用 `{name, gzb64, sha256}`；send 只需要 `{name}`，并且要列出全部附件 |
| `saveDraft` | `true` | compose 结束时存草稿 |
| `uploadTimeoutSec` | `60` | 每个附件最多等待上传完成的秒数 |

### 推荐：`robotgo-mcp webmail`

模板已经编进 `robotgo-mcp`。一条命令完成打包、提交、等结果，不用生成源码文件，也不用把源码抄进 `ego_script_start` 的参数（构建和 token 配置见仓库 README 的 Ego 一节）：

```
robotgo-mcp webmail probe --space 18
robotgo-mcp webmail compose --space 18 --subject-file s.txt --body-file b.txt --attach guide.md --attach notes.md
robotgo-mcp webmail send --confirmed --space 18 --subject-file s.txt --body-file b.txt --attach guide.md --attach notes.md   # 只在用户确认发送之后
```

- 打包结果与 `pack.mjs` 等价，由 `cmd/robotgo-mcp/webmail_test.go` 的 `TestWebmailPackMatchesPackMjs` 检查；附件放不进一份 64 KiB 源码时自动拆成几份，依次提交。
- 每份输出两行：终态一行，`M3X8_RESULT {json}` 一行；任务失败或没有结果行时打印完整输出。遇到失败或 `"ok":false` 就停，不提交后面的份。
- 退出码：0 全部 `"ok":true`；1 任务失败或结果为 `"ok":false`；2 什么都没发出；3 结果未知。

下面的 `pack.mjs` 加 `ego-run` 仍然可用，适合要先看生成的源码时。

### 附件：用 `pack.mjs` 生成源码

```
node docs/ego-webmail/pack.mjs --action compose --space 18 \
  --subject-file s.txt --body-file b.txt [--site auto] [--tab label] --out out/ guide.md notes.md
```

它会：

- 对每个文件做 gzip 和 base64 编码，并计算 sha256，填进 PARAMS；
- 单份源码超过 64 KiB（65 536 字节）时，按文件把附件贪心地分批，依次输出 `compose-1.mjs`、`compose-2.mjs`；
- 在 stdout 上每份源码打印一行：`compose-1.mjs <字节数> bytes: guide.md`。

逐份用 `robotgo-mcp ego-run <文件>` 提交（用法见仓库 README 的 Ego 一节），不要把源码抄进 `ego_script_start` 的参数。compose 可以重复运行：它会复用已经打开的写信窗口，主题和正文已经一致的不重写，附件区里已有同名文件的不重传。

```
node docs/ego-webmail/pack.mjs --action probe --space 18 --out out/
robotgo-mcp ego-run out/probe-1.mjs
robotgo-mcp ego-run out/compose-1.mjs
robotgo-mcp ego-run --confirmed out/send-1.mjs   # 只在用户确认发送之后
```

退出码：

- 参数错误时为 1；
- 某个文件单独放进一份源码也超出预算时为 2，并打印 `too large: <name>`。

`--budget N` 只用于测试（#25），用来把预算压小。

## 返回值

成功：

- `probe`：`{ok:true, action:'probe', probe}`
- `compose`：`{ok:true, action:'compose', opened, wrote:{subject, body}, uploadedNow:[…], draftSaved, probe}`
  - `draftSaved` 取值为 `true`、`false`、`'unknown'` 或 `'unavailable'`：分别表示观察到保存成功、观察到保存失败、已点击但没有可靠结果、无法唯一定位保存控件。`unknown` / `'unavailable'` 不会触发第二次点击；如实回执即可，不要求用户另行核对草稿箱。
- `send`：`{ok:true, action:'send', sent, waitedSec, signals:{success, failure, dialog, composerGone}}`
  - `sent` 取值为 `true`、`false` 或 `'unknown'`。
  - 结果是 `'unknown'` 时**不要重发**，请用户去“已发送”里核对。

`probe` 对象的字段：`{provider, loggedIn, composeOpen, recipientCount, subjectLength, bodyLength, attachments:[{name, uploaded}]}`。`attachments` 只列 PARAMS 里给出的附件名中页面上找得到的那些：单独 `probe` 时要核对附件，就用 `--attach` 列出附件名（只取文件名，不读文件）；不列时它永远是 `[]`，不表示附件丢了。

失败时统一为 `{ok:false, action, error, …}`：

| error | 附加字段 | 含义 |
|---|---|---|
| `bad_params` | `field` | PARAMS 校验不通过，没有动页面 |
| `user_has_control` | — | Space 归用户控制。模板不会去抢回控制权 |
| `not_logged_in` | `probe` | 页面是登录页 |
| `ambiguous` | `what`：`tab`、`composer` 或 `send` | 有多个候选，无法唯一确定 |
| `unsupported` | `missing` | 通用层和覆盖层都找不到某个控件 |
| `attachment_failed` | `name`、`reason`：`sha256`、`upload_error` 或 `timeout` | 附件校验失败、上传失败或等待超时 |
| `precheck_failed` | `reasons`、`probe`，有时还有 `sendCount` | 发送前检查没通过，**没有点击** |
| `script_error` | `stage` | 意外异常，只报告阶段名 |

`reasons` 的取值：`no_recipient`、`subject_mismatch`、`body_mismatch`、`attachments_mismatch`、`attachment_not_uploaded`、`send_control_count`、`composer_closed`。

## 覆盖表 `SITES`

模板里 `// === M3X8 SITES BEGIN/END ===` 之间的一张纯数据表。启动时会校验它的结构，**值不能是函数**。覆盖层只往通用层上**追加**：先试覆盖层给的选择器，找不到再走通用层。

| 键 | 说明 |
|---|---|
| `id`、`hosts` | `location.hostname` 等于某个 host，或以 `.host` 结尾，就算匹配 |
| `verified` | `'untested'`，或者实测记录，如 `'163 live YYYY-MM-DD'` |
| `words` | 追加到词表，如 `{compose:['写 信']}` |
| `recipient` | `{field, container, chip}`：收件人输入框（取 composer 里第一个可见的；找不到时走通用层）、收件人容器、地址块的选择器 |
| `send` | `{duplicates:'top-bottom'}`：上下各有一个同名发送按钮时，取上面那个 |
| `editor` | `{iframe}`：正文 iframe 的选择器 |
| `file` | `{selector}`：file input 不在写信窗口里时使用 |
| `draft` | `{scope}`：草稿按钮不在模板 root 内时，从 root 向上找最近含可见 `scope` 的祖先；必须恰好有一个可见 scope，且其中能找到草稿按钮，否则为 `'unavailable'` |
| `signals` | `{success, failure, dialog, upload:{busy, fail, retry}}`：追加的文案或选择器。`retry` 是附件条目旁链接或按钮的文字：出现就算上传失败，不管失败文案是什么（通用层已有 `续传`、`重试`、`重新上传`、`Retry`） |
| `loggedInHint` | `{loggedOut:[选择器]}`：可见即视为登录表单在显示，例如 163 的跨域登录 iframe |
| `notes` | 说明 |

现状：

- netease 的草稿按钮使用工具栏 scope 回退；其余站点选择器仍待实测后补上；
- qq、gmail、outlook 三行**都没有实测**。

## 测试

```
node --test --test-reporter=tap 'docs/ego-webmail/test/*.test.mjs'
node docs/ego-webmail/test/mutate.mjs
```

- 需要 Node 24 和 Chromium（默认用 `/snap/bin/chromium`，`M3X8_CHROMIUM` 可以指定别的路径），不需要邮箱账号。
- glob 必须加引号，由 Node 自己展开：Node 24 会把传进来的目录当成测试文件。
- harness 的工作目录放在 `$HOME/m3x8-run-*`：snap 版 Chromium 看不到 `$HOME` 下的隐藏目录，也看不到自己私有的 `/tmp`。
- 浏览器用 CDP `Browser.close` 关闭，因为沙箱里可能无法给它发信号。运行结束后这些目录会被删除。
- `mutate.mjs` 先跑一遍不做变异的全套基线，必须全绿；然后每个变异体只跑其指定用例。模板中的 `/*M:<name>*/ … /*/M*/` 标记和 fixture 变异都必须杀死对应测试，否则退出码为 1。`M3X8_JOBS` 控制并发数，默认 3。
- **CI 不跑这些 Node 测试**：这个目录下只有 `embed.go` 一个 Go 文件（把模板编进 `robotgo-mcp`），CI 只编译它。Go 打包与 `pack.mjs` 的等价性由 `go test ./cmd/robotgo-mcp` 里的 `TestWebmailPackMatchesPackMjs` 检查，PATH 上没有 `node` 时这条会跳过。
