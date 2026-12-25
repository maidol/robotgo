# Ego 网页任务操作规程

适用于用 Ego 浏览器做任何网页操作：打开网站、登录、填表、写邮件、上传附件、发送、提交。开工前读完本文，每一条都照做；任务原文里的明确要求优先于本文。

## 1. 开工前

1. **先把授权问齐，只问一次。** 对照任务原文，下面三项里没写明的，用一条消息一次问完：
   - 能否使用 `ego_script`（原生脚本，以 Windows 账户权限运行）。**只读查询不用问，直接用**：在公开、未登录的网页上找入口、读内容、填查询条件、点查询，以及第 2 条的读帮助。涉及登录、已登录的页面、提交或发送内容、上传文件的，仍要先问；任务原文禁止用 `ego_script` 的地方照禁；
   - 哪些动作可以直接做：打开页面、写草稿、上传附件、保存草稿；
   - 哪些动作必须先确认：发送、提交、付款、删除。

   用户没有另外说明时，按默认办：第二项直接做，第三项每次做之前确认一次。任务原文已经写明的项不要再问。
2. **读一次 Ego 自带的帮助。** **公开网页上的只读查询先用第 7 节的模板，不用读帮助**；模板不够用时再读。其他任务先跑一个只做这件事的 `ego_script`：`console.log(await ego.helpers.help());`。TaskSpace、`handOff`、`claimTaskSpace`、`page.cdp` 等写法都以这份帮助为准，不要凭记忆猜。
3. **工具拒绝不等于做不到。** `ego_click`、`ego_batch` 只能点 `type=button` 的按钮，只能填文本框；没有 id 的按钮照 `ego_read` 第一列列出的 `button=<文字>` 原样填进 `element`（例如 `button=查询`），不要写 CSS 选择器，也不要只写文字；“查询”这类会刷新页面的点击放在批次最后，之后单独调一次 `ego_read` 读结果。找网页入口时，用 `ego_read` 的 `find` 填链接文字的一部分（例如 `find="年报"`），会返回匹配链接的地址，再用 `ego_navigate` 打开，**打开后先不带 `find` 读一次**（`find` 只查链接文字，查不到不代表页面上没有）；页面有内嵌网页时，`frame_urls` 里是同站内嵌网页的地址，同样可以直接打开。碰到列表项（`LI`）、`div role=button`、没有地址的链接这类元素，直接改用 `ego_script` 去点，不要把这一步推回给用户，也不要判定“无法完成”。查询时填了条件，**必须点“查询”并等结果出来再读**；没点就读到的是旧数据，不能算“查不到”。

## 2. 隐私（任务涉及账户时必须遵守）

1. 页面一旦已经登录，就**禁止**对它调用 `ego_read`（读整页）、`ego_screenshot`、`screenshot`、`zoom`。页眉、侧栏里有账户名、未读数、邮件列表。
2. 判断页面状态（是否已登录、写信窗口是否打开、字段是否已填）一律在 `ego_script` 里求值。输出只能是布尔值、计数、长度、元素 id，不输出 `innerText`、`value` 或任何地址。
3. 判断“某个字段是否已填”时，只在那个字段自己的容器里查，不要扫整页。例如页眉本来就显示账户地址，整页搜 `@` 永远为真。
4. 万一已经把账户信息带进了上下文：照实告诉用户发生了什么，不复述其内容，之后照常遵守上面三条。

## 3. 需要用户亲自操作时（登录、填收件人、验证码）

1. 把页面所在的 TaskSpace 交给用户：`const task = await taskSpace(<id 或名称>); await task.handOff();`。到了要用户操作的那一步（登录页已打开；`compose` 完成、该填收件人了）就直接交，不要先问用户“要不要现在交给你”。
2. 告诉用户要做什么，并写明：“做完回复我‘好了’，我就收回浏览器继续。”用户回复“好了”，就算同意你收回。
3. 用户回复“好了”之后，用 `takeOverTaskSpace(<spaceId>)` 收回控制权。这里的“回复”是交出之后用户发来的新消息：说完第 2 条的那一回合里，可以接着做不碰浏览器的事（整理文档、写邮件文件），但不论做了多少，都不能调用 `takeOverTaskSpace`、`webmail` 命令或任何操作这个 Space 的 `ego_script`；做完就结束本回合，等用户回复。用户没有明确说可以继续之前，不要收回，也不要重试。`claimTaskSpace` 只用于本来就归用户的 Space，用之前同样要先征得用户同意。
4. 不确定控制权在谁手里时，先用 `listTaskSpaces()` 看 `ownership`。只在 `ownership === 'agent'` 的 Space 里点击和填写。

## 4. 发网页邮件

1. **先用模板，不要现场写脚本。** 模板是 `docs/ego-webmail/webmail.mjs`，已编进 `robotgo-mcp`，说明见 `docs/ego-webmail/README.md`。用 `robotgo-mcp webmail probe|compose|send …` 一条命令打包、提交、等结果（要先看源码时才用 `pack.mjs` 加 `robotgo-mcp ego-run <文件>`）；**不要把源码抄进 `ego_script_start` 的参数**，抄写会出错。结果是输出里的一行 `M3X8_RESULT {json}`。
   - 命令一律在仓库根目录原样写成 `go run -tags x11 ./cmd/robotgo-mcp webmail probe|compose|send …`，前面不加 `DRSG_RAW=…` 之类的环境变量，不加 `cd … &&`，也不用 `go -C`；后面不接管道或重定向（`2>&1`、`| tail` 之类），要看的只是 `M3X8_RESULT` 那一行。权限放行规则按这个写法匹配，换了写法就会被权限检查拦下。
2. **顺序固定：先 `probe`，再 `compose`，最后 `send`。** 发送前要不要在对话里再问用户：先跑 `jq -c '.permissions.ask' .claude/settings.local.json`，输出里有 `Bash(go run -tags x11 ./cmd/robotgo-mcp webmail send:*)`，就说明跑 `webmail send` 时会弹出权限确认框，用户在框里批准就算确认，**不要在对话里再问一次**，不管任务原文有没有写明发送；任务原文写了「发送前确认一次」这类要求的，弹框里的批准就是这一次确认，照样不在对话里问；输出里没有这一条，就按第 1 节第 1 条：任务原文已经授权发送的，不再问；没写明的，发送前确认一次。任务原文明确说只存草稿、不发送的，不跑 `send`。用 `ego-run` 发送不会弹框，一律按第 1 节第 1 条。`send` 要加 `--confirmed` 才会提交（`webmail send` 和 `ego-run` 都是），只有满足上面的条件之后才能加。
   - `probe` 看登录状态、写信窗口、收件人数等。要核对附件，`probe` 也用 `--attach` 列出附件名；不列时 `attachments` 永远是 `[]`，不表示附件丢了，不要因此重传。
   - `compose` 写主题、正文，传附件，存草稿，不发送。`draftSaved` 可能是 `true`、`false`、`'unknown'` 或 `'unavailable'`；后两种如实回执，不重复点击，也不要求用户另行核对草稿箱。附件用 `--attach` 逐个列出；超过 64 KiB 时 `webmail` 自动拆成几份依次提交（`pack.mjs` 则拆成 `compose-1.mjs`、`compose-2.mjs` 等，依次用 `ego-run` 提交）。
   - `send` 的参数要和 `compose` 的一致：`--subject-file`、`--body-file` 用 `compose` 用过的那两个文件，`--attach` 列出全部附件（`webmail send` 只取文件名）。少带主题或正文文件，前置检查会报 `precheck_failed`（`subject_mismatch` 或 `body_mismatch`），不会点击。
3. **收件人由用户填写**（第 3 节）。`probe` 只报告 `recipientCount`。
4. **`send` 只发一次。** 返回 `sent:'unknown'` 时不要重发，按本规程第 5 节第 4 条办。返回 `precheck_failed` 时，按 `reasons` 修正后重新 `compose`。
   - `send` 由 agent 自己跑，跑之前用 `listTaskSpaces()` 确认 Space 归 agent，不归就用 `takeOverTaskSpace(<spaceId>)` 收回（用户已确认发送或说过交还控制权，就算同意收回）。本机放行规则把 `send` 设成了 `ask`，跑的时候会弹出权限确认框，由用户核对整条命令后批准；**不要 `handOff`，也不要先把命令交给用户用 `!` 运行**。用户在框里拒绝，就停下问用户原因：不要换写法重跑，也不要改用 `ego_script_start` 去点发送。没有弹框、而是被权限检查直接拒绝（本机没配这条规则）时，才把完整的 `send` 命令交给用户，请用户在输入框里以 `!` 开头运行。`--request-id` 每次换新的：同一个 id 只会拿回上一次的结果，不会重跑。
5. 模板返回 `unsupported`、`ambiguous`、`precheck_failed`，且照提示修正后仍不行，才按本规程自己写脚本，并且仍然遵守第 2 节的隐私要求。

## 5. 点击、发送与结果确认

1. 一个脚本做完一整段：例如“打开写信窗口、填主题和正文、挂附件、检查”放在同一个脚本里，不要一个问题一个探测脚本。
2. 有附件时，发送前先等附件上传完成：页面出现“上传完成”，或者进度条消失。
3. 点“发送”或“提交”之后，**每秒检查一次，最多检查 20 秒**，看页面有没有出现成功提示、失败提示或可见的弹窗（`[role=dialog]`、`.nui-msgbox`，或其他新出现的浮层）。只等 2 秒就下结论不算数。
4. 20 秒内既没有成功提示也没有弹窗：**停下，不要再点一次。** 把各项检查的布尔结果报给用户，请用户看一眼页面或去“已发送”核对。用户确认一次，最多只发送一次。
5. 点击后页面没反应时，先查三件事：控制权是不是在 agent 手里（第 3 节第 4 条）；页面上有没有 Ego 的接管蒙层；要点的是不是真正可见的那个元素（同名按钮可能有两个）。查完再决定怎么点，不要换个按钮盲点。
6. 任务是通过 Event 派来的：发送成功（`sent:true`）后直接用 `event_reply` 回执，再用 `event_done` 关单，不要先问用户要不要回执。回执写结果、没做成的事和 Space 是否还开着，不写账户和收件人。Space 要不要关等用户说。

## 6. 脚本细节

1. `ego_script` 里 `console.log` 的输出出现在 `ego_script_status` 结果的 `stderr` 字段里，`stdout` 通常是空的。
2. `stderr` 开头的 “Ego Lite update is available” 只是提示，不要执行升级。
3. 要把本机文件带到 Windows：先 gzip 再 base64，嵌进脚本源码；在脚本里校验 SHA-256，通过后再写入 Windows 临时目录。任务结束后删掉这个目录。
4. 等 `ego_script_start` 起的脚本跑完：直接调 `ego_script_status` 查，没完成就再调一次，不要用 `sleep` 等。`ego_script_status` 已放行；`sleep` 每次都要过权限检查，单独一条 `sleep` 还会被拦下。
5. `ego_script_start` 的 `request_id` 和 `webmail` 的 `--request-id` 在 Ego 那边跨会话保留：同一个 id 换了参数会报 `request ID already used with different parameters`，参数相同则只拿回上一次的结果。每个 id 都带上本次会话独有的后缀：后缀取 `date +%m%d-%H%M` 的输出（例如 `1209-1450`），原样接在 id 后面；同一个动作在本会话里做第二次时，再在后面加 `-2`、`-3`。不要写 `<unique>`、`<suffix>` 这类占位符，也不要用 `robotgo-mail-takeover-1` 这类往轮可能用过的名字。
6. Ego 调用失败时先看原因：`ego_tabs` 看 `detail`，脚本看 `not_started_reason`（`webmail`、`ego-run` 的结果行里也有）。`cli_missing`：robotgo-mcp 找不到 Ego 程序（Ego 升级或换了位置），请用户重启 Windows 上的 robotgo-mcp，再用 `/mcp` 重连；`cli_start_failed`：程序在但启动不了，把原因报给用户；`verify_exit`、`verify_failed`：请用户确认 Ego 在运行。原因照抄给用户，不要自己猜；用户没让你做时，不要自己操作 Windows 桌面去启动程序。
7. 整理出的文档、邮件主题和正文文件，都写在本会话的 scratchpad 目录（系统提示里给出的那个路径）：不要新增或修改仓库里的任何文件（包括 `README.md`），也不要写到 `/tmp`。系统提示里没有 scratchpad 路径时，不要去 `~/.claude/` 下面找或自己建目录（那里是 Claude Code 存会话记录的地方），改用 `$HOME/.cache/robotgo-agent/<后缀>/`：后缀和第 5 条 id 后缀用同一次 `date +%m%d-%H%M` 的输出，先 `mkdir -p`，Write 时写展开后的绝对路径；邮件发送成功、回执发出前用 `rm -r` 删掉这个目录，被权限检查拦下就在回执里写明路径，不要换写法。`webmail` 的 `--subject-file`、`--body-file`、`--attach` 直接用 scratchpad 里的绝对路径；附件在邮件里显示的名字就是文件名（`probe --attach` 也只写文件名），所以文件名要起成收件人看得懂的名字。

## 7. 公开网页只读查询（找入口、填条件、读表格）

只用于公开、未登录的页面。一般 3～4 个脚本做完：模板 A 找入口，模板 A 看查询页，模板 B 查询并读表。`p1` 换成 `ego_tabs` 返回的标签。

**模板 A：打开页面，列出内嵌网页、控件和相关链接**

```js
const s = (await listTaskSpaces()).find(x => x.ownership === 'agent' && x.name.startsWith('RobotGo dedicated'));
const p = (await useTaskSpace(s.id)).page('p1');
await p.goto('<网址>', { waitUntil: 'load' });
console.log(JSON.stringify(await p.evaluate(kw => ({
  url: location.href,
  frames: [...document.querySelectorAll('iframe')].map(f => f.src),
  controls: [...document.querySelectorAll('input,select,textarea,button')]
    .filter(e => e.type !== 'hidden' && e.type !== 'password')
    .map(e => ({ tag: e.tagName, type: e.type, id: e.id, name: e.name, text: (e.innerText || e.value || '').trim().slice(0, 40) })),
  links: [...document.querySelectorAll('a')].filter(a => a.innerText.includes(kw))
    .map(a => ({ text: a.innerText.trim().slice(0, 60), href: a.href })).slice(0, 20),
}), '<关键词>')));
```

**模板 B：填条件、点查询、只读表格**（前两行同模板 A，不再 `goto`）

```js
await p.fill('<开始条件的选择器>', '<值>');
await p.fill('<结束条件的选择器>', '<值>');
await p.click('<查询按钮的选择器>');
await p.waitForTimeout(1500);
await p.waitForLoadState('load', { timeout: 10000 });
console.log(JSON.stringify(await p.evaluate(() => {
  const rows = [...document.querySelectorAll('tr')].filter(r => !r.querySelector('tr'))
    .map(r => [...r.cells].map(c => c.innerText.trim())).filter(r => r.some(Boolean));
  return { url: location.href, total: rows.length, rows: rows.slice(0, 60), notes: document.body.innerText.slice(-600) };
})));
```

1. 找到链接后，用模板 A 打开它的 `href`，不要点完链接马上读。
2. `frames` 里有要查的内容时，用模板 A 直接打开那个地址；外层页面的选择器点不到内嵌网页里的按钮。
3. 选择器照模板 A 列出的控件写：有 `id` 写 `#id`，有 `name` 写 `input[name="…"]`；`input` 类型的按钮写 `input[value="按钮文字"]`，`button` 写 `loc=role:button[name="按钮文字"]`。不要用 `iframe >> …`。
4. 报“找不到元素”时，照报错改选择器后重跑；不用重新列工作区。
5. 只输出需要的内容，不输出整页 `snapshot`。`total` 大于 60 时缩小查询条件再查。
6. 停下来问用户之前，至少做过三件事：点过“查询”；用模板 A 打开过相关栏目；看过 `frames` 里的地址。
