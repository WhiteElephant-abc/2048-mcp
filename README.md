# 2048 MCP

## 运行

```sh
go run . --listen 127.0.0.1:8080
```

网页：http://127.0.0.1:8080/ · MCP：http://127.0.0.1:8080/mcp

```sh
claude mcp add --transport http 2048 http://127.0.0.1:8080/mcp
```

`--help` 查看命令行参数。规则、计分、配色和动画参考 GNOME 2048 50.2（`257a83059ee4e00286140f5d490f433947d04822`），目标 2048，达标后继续。

## 功能

- **MCP**：`get_state` 读取棋盘和状态，`move(direction)` 走一步，`new_game(rows, cols, spawn)` 开新局。`rows`、`cols` 各 1–9 且乘积至少 3；`spawn` 可选 `twos-only`、`twos-and-fours`。工具返回纯文本，所有客户端共享同一局。
- **事件**：stdout 输出 JSONL，事件类型为 `new_game`、`move`、`restore`，包含棋盘、分数、动画所需数据；日志输出到 stderr。
- **持久化**：每次有效移动和新局后保存当前局面到 `$XDG_STATE_HOME/2048-mcp/state.json`，未设置时使用 `~/.local/state/2048-mcp/state.json`；启动时恢复。
- **网页**：通过 SSE 实时显示棋局，提供分数、状态和 Adwaita / Tango / 经典主题切换。
- **重放**：`2048-replay` 读取 JSONL，支持网页回放和视频回放。

## 重放

```sh
2048-replay ~/2048.jsonl
2048-replay ~/2048.jsonl --format video --theme tango --out replay.mp4
```

网页模式启动 HTTP 服务器（默认 `http://127.0.0.1:8081/`），复用实时页面的 UI 和动画。视频模式调用 `ffmpeg`，棋盘配色和动画与网页一致。`2048-replay --help` 查看全部参数。

## 依赖

Go 1.27，`github.com/modelcontextprotocol/go-sdk`、`golang.org/x/image`、`github.com/spf13/pflag`；视频模式使用 `ffmpeg` 和 `fc-match`。
