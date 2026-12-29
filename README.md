# 2048 MCP

```sh
go run . -listen 127.0.0.1:8080
```

- 网页：http://127.0.0.1:8080/
- MCP：http://127.0.0.1:8080/mcp
- 接入：`claude mcp add --transport http 2048 http://127.0.0.1:8080/mcp`

工具输出纯文本，无 `structuredContent`：

- `get_state`：局号、步数、分数、状态、配置、棋盘、合法方向。
- `move(direction)`：`up` / `down` / `left` / `right`。无效时不改状态，输出 `Not applied (...)`。
- `new_game(rows, cols, spawn)`：重建棋局。`rows`、`cols` 各 1–9 且乘积至少 3；`spawn` 默认 `twos-only`，可选 `twos-and-fours`（10% 出 4）。

目标固定 2048，达标后继续。网页只读，仅能切换本地主题。无认证，默认只监听本机。Go 1.27，唯一直接依赖 `github.com/modelcontextprotocol/go-sdk v1.9.1`。

stdout 只输出 JSONL 事件，每行一个对象：

- `new_game`：启动新局或 MCP 调用 `new_game`，带开局 `spawns` 和最终 `state`。
- `move`：带 `direction`、`slide_board`、`movements`、`spawns`、`target_reached_now` 和最终 `state`。
- `restore`：从磁盘恢复时输出，带当前 `state`。

每个事件都有 `seq`、`game_id`，`state` 含 `board`、`score`、`config`、`legal_moves`、`moves`、`target_reached`、`finished`。日志输出到 stderr。

当前局面持久化到 `$XDG_STATE_HOME/2048-mcp/state.json`，未设置时为 `~/.local/state/2048-mcp/state.json`；只保存本局当前状态。

参考 GNOME 2048 50.2（`257a83059ee4e00286140f5d490f433947d04822`）。
