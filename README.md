# 2048 MCP

## 运行

```sh
go run . -listen 127.0.0.1:8080
```

- 网页：http://127.0.0.1:8080/
- MCP：http://127.0.0.1:8080/mcp
- SSE：http://127.0.0.1:8080/events
- 接入 MCP：`claude mcp add --transport http 2048 http://127.0.0.1:8080/mcp`

## MCP 工具

工具结果以纯文本返回，所有客户端共享同一局棋。

- `get_state`：返回局号、步数、分数、状态、配置、棋盘和合法方向。
- `move(direction)`：`up` / `down` / `left` / `right`。有效移动会滑动、合并并生成一个方块；方向无法改变棋盘或棋局结束时返回当前状态，并在开头写 `Not applied (...)`。
- `new_game(rows, cols, spawn)`：立即创建并切换到新局。`rows`、`cols` 各 1–9 且乘积至少 3；`spawn` 默认 `twos-only`，可选 `twos-and-fours`（10% 生成 4）。

规则、计分、配色和动画参考 GNOME 2048 50.2（`257a83059ee4e00286140f5d490f433947d04822`）：目标 2048，达标后继续；分数按移动后、生成新方块前的棋盘计算；每个新局记录一次达标。

## 事件与持久化

stdout 输出 JSONL，每行一个事件，每条事件带 `seq`、`game_id`：

- `new_game`：启动新局或 MCP 调用 `new_game`，带开局 `spawns` 和最终 `state`。
- `move`：带 `direction`、`slide_board`、`movements`、`spawns`、`target_reached_now` 和最终 `state`。
- `restore`：从磁盘恢复时输出，带当前 `state`。

`state` 包含 `board`、`score`、`config`、`legal_moves`、`moves`、`target_reached`、`finished`。服务日志输出到 stderr。

每次有效移动和新局后，当前局面原子写入 `$XDG_STATE_HOME/2048-mcp/state.json`，未设置 `XDG_STATE_HOME` 时写入 `~/.local/state/2048-mcp/state.json`。启动时读取该文件继续对局。

## 网页

网页通过 SSE 实时展示当前对局，提供分数、状态、棋盘和主题切换。主题保存在浏览器本地，可切换 Adwaita、Tango、经典。棋盘使用 GNOME 2048 配色，滑动、合并和新方块出现使用 130ms ease-out-cubic 动画。

## 重放

```sh
2048-replay [flags] events.jsonl
```

读取 JSONL 记录生成时间线，合并连续相同的 `restore`。`-game 0` 播放全部对局，指定局号播放该局；`-hold-ms` 设置每步动画后的停顿，默认 300。

网页模式启动 HTTP 服务器，复用实时页面的 HTML、CSS 和动画代码，提供主题切换：

```sh
2048-replay -format web -listen 127.0.0.1:8081 -theme adwaita -hold-ms 300 -game 0 ~/2048.jsonl
```

打开 `http://127.0.0.1:8081/`，每个连接从头播放；`-theme` 指定初始主题。

视频模式调用 `ffmpeg` 输出 MP4，棋盘配色和动画与网页一致，主题由 `-theme` 指定：

```sh
2048-replay -format video -theme tango -out replay.mp4 -width 1280 -height 720 -fps 30 ~/2048.jsonl
```

## 依赖

Go 1.27。直接依赖 `github.com/modelcontextprotocol/go-sdk v1.9.1` 和 `golang.org/x/image v0.49.0`。视频模式使用 `ffmpeg`。
