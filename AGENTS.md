# MailFabrica 开发说明

桌面端使用 Go、Wails v3、React、TypeScript 和 Vite。按任务查阅 [架构](docs/architecture.md)、[本地构建](docs/local-build.md) 或对应功能文档。

## 实现

- 桌面、CLI、MCP 和控制通道共用 `internal/engine` 的命令。新操作同步更新 `commands.json`、实现和测试，界面通过快照读取业务状态。
- 邮件领域和协议不依赖桌面框架。每个账户的网络变更串行执行，由引擎在会话锁内应用同步结果。
- 限制外部输入和附件大小，处理网络与存储失败。保护凭据，隔离邮件 HTML，避免重复发送。
- 使用代码绘制原创图标，中文注释说明关键约束与失败语义。保留用户已有改动。
- 版本从 `VERSION` 读取，发布流程见 [发布说明](docs/release.md)。

## 运行与验证

- `make deps` 安装依赖，`make build` 构建桌面程序和 CLI。
- 演示、测试及自动化使用独立数据目录，例如 `./dist/mailfabrica --demo --data "$(mktemp -d)" --control 7981`。不要使用真实邮箱或凭据。
- 改界面要实际操作并查看截图。[控制协议](docs/control-protocol.md) 的 DOM 截图不含邮件正文，正文要看完整窗口或浏览器截图。
- 提交前运行 `make check`，包含前端构建、格式检查、静态检查、测试与竞态检查。
- 构建后使用 `python3 scripts/smoke.py` 验证演示流程。涉及 macOS 原生窗口时运行 `python3 scripts/native-smoke.py`。
