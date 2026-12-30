const PHASE_MS = 130;
const THEME_KEY = "2048-theme";

const COLORS = {
  adwaita: {
    board: "#deddda",
    empty: "#f6f5f4",
    hudFg: "#2e2a26",
    hudMuted: "#655e57",
    hudLine: "rgba(46, 42, 38, 0.28)",
    dark: false,
    tiles: [
      "#ff7800", "#33d17a", "#3584e4", "#f6d32d", "#9141ac", "#b5835a",
      "#e01b24", "#c64600", "#26a269", "#1a5fb4", "#e5a50a"
    ]
  },
  tango: {
    board: "#babdb6",
    empty: "#ffffff",
    hudFg: "#20221f",
    hudMuted: "#4b4f49",
    hudLine: "rgba(32, 34, 31, 0.3)",
    dark: false,
    tiles: [
      "#fce94f", "#8ae234", "#fcaf3e", "#729fcf", "#ad7fa8", "#c17d11",
      "#ef2929", "#c4a000", "#4e9a06", "#ce5c00", "#204a87"
    ]
  },
  classic: {
    board: "#756452",
    empty: "#baac9a",
    hudFg: "#f9f6f2",
    hudMuted: "#d8cbbb",
    hudLine: "rgba(249, 246, 242, 0.36)",
    dark: true,
    tiles: [
      "#eee4da", "#ede0c8", "#f2b179", "#f59563", "#f67c5f", "#f65e3b",
      "#edcf72", "#edcc61", "#edc850", "#edc53f", "#edc22e", "#3c3a32"
    ]
  }
};

const stageEl = document.getElementById("board-stage");
const boardEl = document.getElementById("board");
const slotsEl = document.getElementById("slots");
const tilesEl = document.getElementById("tiles");
const scoreEl = document.getElementById("score");
const statusEl = document.getElementById("status");
const themeSelect = document.getElementById("theme-select");
const connectionEl = document.getElementById("connection");
const toastEl = document.getElementById("toast");

let paletteName = loadTheme();
let layout = { cols: 4, rows: 4, gap: 10, tile: 120, width: 0, height: 0 };
let latest = null;
let anim = null;
let toastTimer = 0;
let resizeQueued = false;

function loadTheme() {
  const forced = window.__REPLAY_THEME__;
  if (forced && COLORS[forced]) {
    return forced;
  }
  try {
    const name = localStorage.getItem(THEME_KEY);
    if (name && COLORS[name]) {
      return name;
    }
  } catch {}
  return "adwaita";
}

function saveTheme(name) {
  try {
    localStorage.setItem(THEME_KEY, name);
  } catch {}
}

function applyTheme(name, persist) {
  if (!COLORS[name]) {
    name = "adwaita";
  }
  paletteName = name;
  const theme = COLORS[name];
  const root = document.documentElement;
  root.style.setProperty("--board-bg", theme.board);
  root.style.setProperty("--empty-bg", theme.empty);
  root.style.setProperty("--hud-fg", theme.hudFg);
  root.style.setProperty("--hud-muted", theme.hudMuted);
  root.style.setProperty("--hud-line", theme.hudLine);
  root.style.colorScheme = theme.dark ? "dark" : "light";
  themeSelect.value = name;
  for (const tile of tilesEl.children) {
    paintTile(tile, Number(tile.dataset.value));
  }
  if (persist) {
    saveTheme(name);
  }
}

function paintTile(el, value) {
  const color = colorFor(value);
  el.style.setProperty("--tile-bg", color.bg);
  el.style.setProperty("--tile-fg", color.fg);
}

function colorFor(value) {
  const theme = paletteName;
  const exp = Math.max(1, Math.round(Math.log2(value)));

  if (theme === "tango") {
    const base = COLORS.tango.tiles[(exp - 1) % 11];
    if (exp <= 11) {
      return { bg: base, fg: "#ffffff" };
    }
    const bits = exp % 3 === 0 ? 1 : exp % 3 === 1 ? 2 : 4;
    const rgb = base.slice(1).match(/../g).map((part) => {
      const shifted = (parseInt(part, 16) << bits) & 255;
      return shifted.toString(16).padStart(2, "0");
    });
    return { bg: `#${rgb.join("")}`, fg: "#ffffff" };
  }

  if (theme === "classic") {
    const index = Math.min(exp - 1, COLORS.classic.tiles.length - 1);
    return { bg: COLORS.classic.tiles[index], fg: exp <= 2 ? "#776e65" : "#f9f6f2" };
  }

  const index = Math.min(exp - 1, COLORS.adwaita.tiles.length - 1);
  return { bg: COLORS.adwaita.tiles[index], fg: "#ffffff" };
}

function easeOutCubic(t) {
  return 1 - Math.pow(1 - t, 3);
}

function cellKey(row, col) {
  return `${row},${col}`;
}

function computeLayout(cols, rows) {
  const stageWidth = Math.max(stageEl.clientWidth, 200);
  const stageHeight = Math.max(stageEl.clientHeight, 200);
  const shortSide = Math.min(stageWidth, stageHeight);
  const margin = Math.max(10, Math.min(28, shortSide * 0.025));
  const gap = Math.max(4, Math.min(12, shortSide / 78));
  let tile = Math.min(
    (stageWidth - margin * 2 - gap * (cols + 1)) / cols,
    (stageHeight - margin * 1.4 - gap * (rows + 1)) / rows
  );
  tile = Math.max(8, tile);
  return {
    cols,
    rows,
    gap,
    tile,
    width: cols * tile + gap * (cols + 1),
    height: rows * tile + gap * (rows + 1)
  };
}

function prepareBoard(config) {
  layout = computeLayout(config.cols, config.rows);
  boardEl.style.width = `${layout.width}px`;
  boardEl.style.height = `${layout.height}px`;
  boardEl.style.setProperty("--tile", `${layout.tile}px`);
  boardEl.style.setProperty("--radius", `${layout.tile / 20}px`);

  slotsEl.replaceChildren();
  for (let row = 0; row < layout.rows; row++) {
    for (let col = 0; col < layout.cols; col++) {
      const slot = document.createElement("div");
      slot.className = "slot";
      positionElement(slot, row, col);
      slotsEl.append(slot);
    }
  }
}

function cellPosition(row, col) {
  return {
    x: layout.gap + col * (layout.tile + layout.gap),
    y: layout.gap + row * (layout.tile + layout.gap)
  };
}

function setTransform(el, x, y, scale) {
  let transform = `translate(${x}px, ${y}px)`;
  if (scale !== undefined && scale !== 1) {
    transform += ` scale(${scale})`;
  }
  el.style.transform = transform;
}

function positionElement(el, row, col, dx = 0, dy = 0, scale = 1, opacity = 1) {
  const p = cellPosition(row, col);
  setTransform(el, p.x + dx, p.y + dy, scale);
  el.style.opacity = String(opacity);
}

function createTile(value) {
  const el = document.createElement("div");
  el.className = "tile";
  el.dataset.value = String(value);
  const label = document.createElement("span");
  label.textContent = String(value);
  el.append(label);
  paintTile(el, value);
  return el;
}

function addStaticTile(value, row, col) {
  if (!value) {
    return;
  }
  const el = createTile(value);
  positionElement(el, row, col);
  tilesEl.append(el);
}

function drawStatic(board) {
  tilesEl.replaceChildren();
  if (!board) {
    return;
  }
  for (let row = 0; row < board.length; row++) {
    for (let col = 0; col < board[row].length; col++) {
      addStaticTile(board[row][col], row, col);
    }
  }
}

function updateHeader(state, final) {
  scoreEl.textContent = String(state.score);
  let label = "进行中";
  if (final && state.finished) {
    label = "游戏结束";
  } else if (state.target_reached) {
    label = "已达标";
  }
  statusEl.textContent = label;
  statusEl.classList.toggle("is-over", Boolean(final && state.finished));
  updateAria(state);
}

function updateAria(state) {
  const cells = state.board.map((row) => row.map((value) => (value === 0 ? "空" : String(value))).join("、"));
  boardEl.setAttribute("aria-label", `2048 棋盘：${cells.join("；")}`);
}

function hideToast() {
  clearTimeout(toastTimer);
  toastTimer = 0;
  toastEl.hidden = true;
}

function showToast(text) {
  clearTimeout(toastTimer);
  toastEl.textContent = text;
  toastEl.hidden = true;
  void toastEl.offsetWidth;
  toastEl.hidden = false;
  toastTimer = setTimeout(hideToast, 2800);
}

function stopAnimation() {
  if (!anim) {
    return;
  }
  const current = anim;
  anim = null;
  current.finish();
}

function renderStatic(state) {
  stopAnimation();
  hideToast();
  latest = state;
  prepareBoard(state.config);
  drawStatic(state.board);
  updateHeader(state, true);
}

function playEvent(ev) {
  const state = ev.state;
  latest = state;
  prepareBoard(state.config);
  updateHeader(state, false);

  let phase = ev.type === "move" ? "slide" : "spawn";
  let raf = 0;
  let start = 0;
  let ended = false;
  let movers = [];
  let spawners = [];
  let control = null;

  function setupSlide() {
    tilesEl.replaceChildren();
    movers = [];
    const destinations = new Set((ev.movements || []).map((m) => cellKey(m.to.row, m.to.col)));
    const slideBoard = ev.slide_board || [];

    for (let row = 0; row < slideBoard.length; row++) {
      for (let col = 0; col < slideBoard[row].length; col++) {
        const value = slideBoard[row][col];
        if (value && !destinations.has(cellKey(row, col))) {
          addStaticTile(value, row, col);
        }
      }
    }

    for (const movement of ev.movements || []) {
      const el = createTile(movement.value);
      const from = cellPosition(movement.from.row, movement.from.col);
      const to = cellPosition(movement.to.row, movement.to.col);
      el.style.opacity = "1";
      setTransform(el, from.x, from.y);
      tilesEl.append(el);
      movers.push({ el, from, to });
    }
  }

  function beginSpawn() {
    phase = "spawn";
    start = 0;
    spawners = [];
    tilesEl.replaceChildren();
    const spawned = new Set((ev.spawns || []).map((s) => cellKey(s.row, s.col)));
    const board = state.board || [];

    for (let row = 0; row < board.length; row++) {
      for (let col = 0; col < board[row].length; col++) {
        const value = board[row][col];
        if (!value) {
          continue;
        }
        const el = createTile(value);
        if (spawned.has(cellKey(row, col))) {
          positionElement(el, row, col, 0, 0, 1, 0);
          spawners.push({ el, row, col });
        } else {
          positionElement(el, row, col);
        }
        tilesEl.append(el);
      }
    }
  }

  function finalize() {
    if (ended) {
      return;
    }
    ended = true;
    if (raf) {
      cancelAnimationFrame(raf);
      raf = 0;
    }
    if (anim === control) {
      anim = null;
    }
    drawStatic(state.board);
    updateHeader(state, true);
  }

  function frame(now) {
    if (ended) {
      return;
    }
    if (!start) {
      start = now;
    }
    const t = Math.min(1, (now - start) / PHASE_MS);
    const eased = easeOutCubic(t);

    if (phase === "slide") {
      for (const mover of movers) {
        setTransform(
          mover.el,
          mover.from.x + (mover.to.x - mover.from.x) * eased,
          mover.from.y + (mover.to.y - mover.from.y) * eased
        );
      }
      if (t >= 1) {
        beginSpawn();
        raf = requestAnimationFrame(frame);
        return;
      }
    } else {
      const scale = 1 + 0.1 * (1 - 2 * Math.abs(eased - 0.5));
      for (const spawner of spawners) {
        positionElement(spawner.el, spawner.row, spawner.col, 0, 0, scale, eased);
      }
      if (t >= 1) {
        finalize();
        return;
      }
    }

    raf = requestAnimationFrame(frame);
  }

  control = { finish: finalize };
  anim = control;
  if (phase === "slide") {
    setupSlide();
  } else {
    beginSpawn();
  }
  raf = requestAnimationFrame(frame);
}

function handleEvent(ev) {
  if (!ev || !ev.state) {
    return;
  }
  stopAnimation();
  hideToast();
  playEvent(ev);
  if (ev.target_reached_now) {
    showToast("2048！");
  }
}

function relayoutIfNeeded() {
  if (!latest) {
    return;
  }
  const next = computeLayout(latest.config.cols, latest.config.rows);
  if (
    next.cols === layout.cols &&
    next.rows === layout.rows &&
    Math.abs(next.width - layout.width) < 0.5 &&
    Math.abs(next.height - layout.height) < 0.5
  ) {
    return;
  }
  stopAnimation();
  prepareBoard(latest.config);
  drawStatic(latest.board);
  updateHeader(latest, true);
}

function scheduleRelayout() {
  if (resizeQueued) {
    return;
  }
  resizeQueued = true;
  requestAnimationFrame(() => {
    resizeQueued = false;
    relayoutIfNeeded();
  });
}

function readEvent(event) {
  try {
    return JSON.parse(event.data);
  } catch {
    return null;
  }
}

function connect() {
  const source = new EventSource("/events");
  source.onopen = () => {
    connectionEl.hidden = true;
  };
  source.onerror = () => {
    connectionEl.hidden = false;
  };
  source.addEventListener("state", (event) => {
    const snapshot = readEvent(event);
    if (snapshot && snapshot.state) {
      connectionEl.hidden = true;
      renderStatic(snapshot.state);
    }
  });
  source.addEventListener("new_game", (event) => {
    const ev = readEvent(event);
    if (ev && ev.type === "new_game") {
      handleEvent(ev);
    }
  });
  source.addEventListener("move", (event) => {
    const ev = readEvent(event);
    if (ev && ev.type === "move") {
      handleEvent(ev);
    }
  });
}

themeSelect.value = paletteName;
applyTheme(paletteName, false);
prepareBoard({ rows: 4, cols: 4 });

themeSelect.addEventListener("change", () => {
  applyTheme(themeSelect.value, true);
});

new ResizeObserver(scheduleRelayout).observe(stageEl);

connect();
