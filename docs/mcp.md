# MailFabrica MCP 服务器

`mailfabrica-cli mcp` 通过 [Model Context Protocol](https://modelcontextprotocol.io) 把 MailFabrica 交给 AI agent：
stdin/stdout 上按行分隔的 JSON-RPC 2.0，当前 Go 服务器返回协议版本 `2024-11-05`。
日志写 stderr。

可选择以下后端。

| 模式 | 命令 | 驱动什么 |
|---|---|---|
| 无界面（默认） | `mailfabrica-cli mcp [--data DIR] [--demo]` | 进程内的引擎会话，没有窗口。收信、发信、下载正文会等到完成再返回。 |
| 只读缓存 | `mailfabrica-cli mcp --cache-only [--data DIR]` | 只查询已有缓存，桌面可照常运行。 |
| 远程 | `mailfabrica-cli mcp --control 7981` | 用 `mailfabrica --control 7981` 启动的桌面程序（回环 TCP JSON 行，见 [control-protocol.md](control-protocol.md)）。 |

`--demo` 用内存里的演示邮箱，不碰网络也不碰真实数据，适合先试一遍。无界面模式和桌面程序同时用同一个数据目录可能冲突，
并发查信请用只读缓存，需要控制桌面时才用远程模式。

## 只读缓存

`--cache-only` 和 `--demo`、`--control` 互斥。只公开并允许 `mail_accounts`、`mail_folders`、`mail_list`、`mail_search`、`mail_read`。列表可指定账户和文件夹。搜索覆盖所有账户的收件箱，匹配主题、发件人和预览。读取正文需要索引记录和对应的本地 EML，缺正文返回 `isError: true`，不触发下载或标记已读。

```mermaid
flowchart LR
  A[CLI 或 MCP] --> B[QueryCache 校验查询]
  B --> C[LoadMail 读取账户与文件夹]
  C --> D[按需加载索引或 EML]
  D --> E[返回结果或缓存错误]
```

每次调用重新读取已落盘的数据，跳过 `engine.New`、凭据和自动同步，不创建目录、不改变桌面选择或搜索词。文件逐个原子替换，跨文件没有事务快照。同步或移动期间可能暂时查不到邮件，可稍后重试。自定义数据目录应通过 `--data` 或 `MAILFABRICA_HOME` 与桌面对齐。

以下工具表描述普通和远程模式。远程 `mail_search` 依赖桌面支持 `message.search`，旧版返回未知命令，不回退到会修改视图的 `view.search`。

## Claude Code / Claude Desktop 配置

```sh
claude mcp add mailfabrica -- mailfabrica-cli mcp
# 或者驱动你正在看的桌面程序：
claude mcp add mailfabrica-app -- mailfabrica-cli mcp --control 7981
```

JSON 配置（`.mcp.json`、Claude Desktop、其他客户端）：

```json
{
  "mcpServers": {
    "mailfabrica": {
      "command": "mailfabrica-cli",
      "args": ["mcp"]
    }
  }
}
```

连桌面程序时用 `"args": ["mcp", "--control", "7981"]`；先试用演示邮箱用 `["--demo", "mcp"]`。

## 工具

邮件用键 `account/uid/folder` 标识（例如 `me-qq-com/1234/INBOX`），`mail_list` 返回的 `key` 可以直接传给其他工具。

| 工具 | 参数 | 作用 |
|---|---|---|
| `mail_execute` | `command`, `params?` | 执行**任意**命令（`message.flag`、`message.move`、`compose.reply`、`contacts.add` ……） |
| `mail_commands` | `search?` | 全部命令的 id、标签、参数说明、当前是否可用 |
| `mail_accounts` | — | 账户列表（不含密码） |
| `mail_folders` | `account` | 文件夹、角色、未读数、总数 |
| `mail_list` | `account?`, `folder?`, `limit?`, `unreadOnly?`, `group?` | 邮件列表，新的在前；给 `account` 不给 `folder` 时是收件箱；都不给是当前视图。`group: true` 时按主题归类，结果在 `rows` 里（每行有封数、未读数、发件人、全部 `keys` 和最新一封 `message`），`limit` 按行算 |
| `mail_read` | `key` | 邮件头 + 正文文本 + 附件列表；本地没有正文时先下载 |
| `mail_search` | `query`, `limit?` | 在当前范围搜索（文件夹范围会搜该账户全部文件夹）；保留原搜索词和选中项 |
| `mail_send` | `to`, `subject`, `body`, `cc?`, `account?` | 写信并发送（`compose.new` → `compose.set` → `compose.send`）；失败时返回服务器的错误 |
| `mail_status` | — | 同步状态：是否忙碌、进度文字、上次同步时间、各账户错误 |
| `ui_screenshot` | `path?` | 窗口截图（仅远程模式） |
| `ui_inspect` | — | 界面状态（仅远程模式） |

AI 助手、发票导出和日历没有单独的工具，用 `mail_execute` 调命令：`ai.config`（设置服务和密钥）、`ai.compose` / `ai.accept` / `ai.dismiss`（写信助手）、
`ai.translate {key?, language?}`（邮件翻译，见 [翻译规则](mail-translation.md)）、`ai.quickReply` / `ai.clearReply` / `ai.status`（快速回复）、`invoice.list` / `invoice.export` / `invoice.status`（发票）、
`calendar.load` / `calendar.days` / `calendar.status`（日历：先 `calendar.load` 读系统日历，再 `calendar.days` 按天取邮件和日程）；
`view.scope` 传 `{"kind": "invoices"}` 切到发票范围。参数见 `mail_commands`。
`ai.*` 只在用户已配置 AI 服务后可用，调用时邮件内容会发给该服务。

`to`、`cc` 可以是字符串（`"a@b.com, c@d.com"`）或字符串数组。`ui_*` 工具只在远程模式的 `tools/list` 里出现。

结果是一个文本块，内容为 JSON；工具执行失败、未知工具或参数错误通过 `isError: true` 返回可读信息。JSON 格式错误是 `-32700`；未知方法是 `-32601`。

当前 Go 服务器公开 tools 能力，不提供 resources 或 prompts。命令发现使用 `mail_commands`，状态使用 `mail_status`。

## 会话示例

```text
→ {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}
→ {"jsonrpc":"2.0","method":"notifications/initialized"}
→ {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"mail_list","arguments":{"limit":5}}}
→ {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"mail_read","arguments":{"key":"demo-mailfabrica-dev/3/INBOX"}}}
→ {"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"mail_send","arguments":{"to":"a@b.com","subject":"你好","body":"测试"}}}
← {"jsonrpc":"2.0","id":4,"result":{"content":[{"type":"text","text":"{\n  \"sent\": true, ..."}],"isError":false}}
```

用管道快速试：

```sh
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | mailfabrica-cli --demo mcp
```
