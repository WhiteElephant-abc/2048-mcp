package replay

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/WhiteElephant-abc/2048-mcp/internal/game"
)

const HudHeight = 52.0

type Layout struct {
	Rows    int
	Cols    int
	Gap     float64
	Tile    float64
	OriginX float64
	OriginY float64
}

type tileColor struct {
	bg color.NRGBA
	fg color.NRGBA
}

type faceKey struct {
	bold    bool
	quarter int
}

type Renderer struct {
	width    int
	height   int
	theme    Theme
	img      *image.RGBA
	bg       color.NRGBA
	empty    color.NRGBA
	hudFg    color.NRGBA
	hudMuted color.NRGBA
	regular  *opentype.Font
	bold     *opentype.Font
	faces    map[faceKey]font.Face
	ras      *vector.Rasterizer
	colors   map[uint64]tileColor
}

func NewRenderer(width, height int, theme Theme) (*Renderer, error) {
	regular, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	bold, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return nil, err
	}
	return &Renderer{
		width:    width,
		height:   height,
		theme:    theme,
		img:      image.NewRGBA(image.Rect(0, 0, width, height)),
		bg:       parseHex(theme.Board),
		empty:    parseHex(theme.Empty),
		hudFg:    parseHex(theme.HudFg),
		hudMuted: parseHex(theme.HudMuted),
		regular:  regular,
		bold:     bold,
		faces:    make(map[faceKey]font.Face),
		ras:      vector.NewRasterizer(1, 1),
		colors:   make(map[uint64]tileColor),
	}, nil
}

func parseHex(hex string) color.NRGBA {
	var r, g, b int
	_, _ = fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
}

func withAlpha(c color.NRGBA, alpha float64) color.NRGBA {
	if alpha < 0 {
		alpha = 0
	}
	if alpha > 1 {
		alpha = 1
	}
	c.A = uint8(math.Round(alpha * 255))
	return c
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func easeOutCubic(t float64) float64 {
	t = clamp(t, 0, 1)
	u := 1 - t
	return 1 - u*u*u
}

func ComputeLayout(width, height, cols, rows int) Layout {
	stageW := float64(width)
	stageH := math.Max(float64(height)-HudHeight, 1)
	shortSide := math.Min(stageW, stageH)
	margin := clamp(shortSide*0.025, 10, 28)
	gap := clamp(shortSide/78, 4, 12)
	tile := math.Min(
		(stageW-margin*2-gap*float64(cols+1))/float64(cols),
		(stageH-margin*1.4-gap*float64(rows+1))/float64(rows),
	)
	tile = math.Max(8, tile)
	boardW := float64(cols)*tile + gap*float64(cols+1)
	boardH := float64(rows)*tile + gap*float64(rows+1)
	return Layout{
		Rows:    rows,
		Cols:    cols,
		Gap:     gap,
		Tile:    tile,
		OriginX: (stageW - boardW) / 2,
		OriginY: HudHeight + (stageH-boardH)/2,
	}
}

func (l Layout) center(row, col int) (float64, float64) {
	x := l.OriginX + l.Gap + float64(col)*(l.Tile+l.Gap) + l.Tile/2
	y := l.OriginY + l.Gap + float64(row)*(l.Tile+l.Gap) + l.Tile/2
	return x, y
}

func hudMetrics(width float64) (padding, themeSlot, gap float64) {
	padding = clamp(width*0.022, 14, 30)
	if width <= 520 {
		return padding, 82, 9
	}
	return padding, 118, 14
}

func (r *Renderer) face(bold bool, px float64) font.Face {
	if px < 1 {
		px = 1
	}
	q := int(math.Round(px * 4))
	key := faceKey{bold: bold, quarter: q}
	if f, ok := r.faces[key]; ok {
		return f
	}
	src := r.regular
	if bold {
		src = r.bold
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    float64(q) / 4,
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		return nil
	}
	r.faces[key] = f
	return f
}

func (r *Renderer) textWidth(s string, px float64, bold bool) float64 {
	f := r.face(bold, px)
	if f == nil {
		return 0
	}
	return float64(font.MeasureString(f, s)) / 64
}

func (r *Renderer) drawText(s string, x, centerY, px float64, bold bool, col color.NRGBA, align string) {
	f := r.face(bold, px)
	if f == nil {
		return
	}
	width := float64(font.MeasureString(f, s)) / 64
	metrics := f.Metrics()
	ascent := float64(metrics.Ascent) / 64
	descent := float64(metrics.Descent) / 64
	baseline := centerY + (ascent-descent)/2

	startX := x
	switch align {
	case "center":
		startX = x - width/2
	case "right":
		startX = x - width
	}
	dot := fixed.Point26_6{
		X: fixed.Int26_6(math.Round(startX * 64)),
		Y: fixed.Int26_6(math.Round(baseline * 64)),
	}
	d := font.Drawer{
		Dst:  r.img,
		Src:  image.NewUniform(col),
		Face: f,
		Dot:  dot,
	}
	d.DrawString(s)
}

func (r *Renderer) fillRoundRect(x, y, w, h, radius float64, col color.NRGBA) {
	if w <= 0 || h <= 0 || col.A == 0 {
		return
	}
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	x1 := int(math.Ceil(x + w))
	y1 := int(math.Ceil(y + h))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > r.width {
		x1 = r.width
	}
	if y1 > r.height {
		y1 = r.height
	}
	if x1 <= x0 || y1 <= y0 {
		return
	}

	z := r.ras
	z.Reset(x1-x0, y1-y0)
	z.DrawOp = draw.Over
	roundRectPath(z, float32(x-float64(x0)), float32(y-float64(y0)), float32(w), float32(h), float32(radius))
	z.Draw(r.img, image.Rect(x0, y0, x1, y1), image.NewUniform(col), image.Point{})
}

func roundRectPath(z *vector.Rasterizer, x, y, w, h, radius float32) {
	r := radius
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	if r <= 0 {
		z.MoveTo(x, y)
		z.LineTo(x+w, y)
		z.LineTo(x+w, y+h)
		z.LineTo(x, y+h)
		z.ClosePath()
		return
	}

	const steps = 8
	arc := func(cx, cy, start float64) {
		for i := 1; i <= steps; i++ {
			a := start + (math.Pi/2)*float64(i)/steps
			z.LineTo(float32(cx+math.Cos(a)*float64(r)), float32(cy+math.Sin(a)*float64(r)))
		}
	}

	z.MoveTo(x+r, y)
	z.LineTo(x+w-r, y)
	arc(float64(x+w-r), float64(y+r), -math.Pi/2)
	z.LineTo(x+w, y+h-r)
	arc(float64(x+w-r), float64(y+h-r), 0)
	z.LineTo(x+r, y+h)
	arc(float64(x+r), float64(y+h-r), math.Pi/2)
	z.LineTo(x, y+r)
	arc(float64(x+r), float64(y+r), math.Pi)
	z.ClosePath()
}

func (r *Renderer) tileColor(value uint64) tileColor {
	if tc, ok := r.colors[value]; ok {
		return tc
	}
	bg, fg := r.theme.TileColors(value)
	tc := tileColor{bg: parseHex(bg), fg: parseHex(fg)}
	r.colors[value] = tc
	return tc
}

func (r *Renderer) drawTile(value uint64, cx, cy, size, alpha float64) {
	if value == 0 || size <= 0 || alpha <= 0 {
		return
	}
	tc := r.tileColor(value)
	r.fillRoundRect(cx-size/2, cy-size/2, size, size, size/20, withAlpha(tc.bg, alpha))
	r.drawText(strconv.FormatUint(value, 10), cx, cy, size/4, true, withAlpha(tc.fg, alpha), "center")
}

func (r *Renderer) drawSlots(l Layout) {
	for row := 0; row < l.Rows; row++ {
		for col := 0; col < l.Cols; col++ {
			cx, cy := l.center(row, col)
			r.fillRoundRect(cx-l.Tile/2, cy-l.Tile/2, l.Tile, l.Tile, l.Tile/20, r.empty)
		}
	}
}

func (r *Renderer) drawBoard(board [][]uint64, l Layout, skip map[string]bool, scale, alpha float64) {
	for row := 0; row < len(board) && row < l.Rows; row++ {
		for col := 0; col < len(board[row]) && col < l.Cols; col++ {
			value := board[row][col]
			if value == 0 {
				continue
			}
			if skip != nil && skip[cellKey(row, col)] {
				continue
			}
			cx, cy := l.center(row, col)
			sz := l.Tile
			a := 1.0
			if scale != 0 {
				sz = l.Tile * scale
				a = alpha
			}
			r.drawTile(value, cx, cy, sz, a)
		}
	}
}

func cellKey(row, col int) string {
	return strconv.Itoa(row) + "," + strconv.Itoa(col)
}

func spawnSet(spawns []game.Spawn) map[string]bool {
	if len(spawns) == 0 {
		return nil
	}
	set := make(map[string]bool, len(spawns))
	for _, s := range spawns {
		set[cellKey(s.Row, s.Col)] = true
	}
	return set
}

func (r *Renderer) drawSpawns(spawns []game.Spawn, l Layout, scale, alpha float64) {
	for _, s := range spawns {
		if s.Row < 0 || s.Row >= l.Rows || s.Col < 0 || s.Col >= l.Cols {
			continue
		}
		cx, cy := l.center(s.Row, s.Col)
		r.drawTile(s.Value, cx, cy, l.Tile*scale, alpha)
	}
}

func (r *Renderer) drawHUD(step *Step) {
	width := float64(r.width)
	const midY = 26.0
	padding, themeSlot, gap := hudMetrics(width)

	r.drawText("SCORE", padding, midY, 12, false, r.hudMuted, "left")
	labelWidth := r.textWidth("SCORE", 12, false)
	r.drawText(strconv.FormatUint(step.State.Score, 10), padding+labelWidth+8, midY, 23, true, r.hudFg, "left")
	r.drawText("2048", width/2, midY, 15, true, r.hudFg, "center")

	status := "PLAYING"
	statusBold := false
	statusColor := r.hudMuted
	if step.State.Finished {
		status = "GAME OVER"
		statusBold = true
		statusColor = r.hudFg
	} else if step.State.TargetReached {
		status = "2048 REACHED"
	}
	rightEdge := width - padding - themeSlot - gap
	r.drawText(status, rightEdge, midY, 12, statusBold, statusColor, "right")
}

func (r *Renderer) Draw(step *Step, localMs float64) *image.RGBA {
	draw.Draw(r.img, r.img.Bounds(), image.NewUniform(r.bg), image.Point{}, draw.Src)
	if localMs < 0 {
		localMs = 0
	}

	rows := step.State.Config.Rows
	cols := step.State.Config.Cols
	l := ComputeLayout(r.width, r.height, cols, rows)
	r.drawSlots(l)

	switch step.Type {
	case "new_game":
		if localMs < PhaseMs {
			e := easeOutCubic(localMs / PhaseMs)
			scale := 1 + 0.1*(1-2*math.Abs(e-0.5))
			r.drawBoard(step.State.Board, l, spawnSet(step.Spawns), 0, 1)
			r.drawSpawns(step.Spawns, l, scale, e)
		} else {
			r.drawBoard(step.State.Board, l, nil, 0, 1)
		}
	case "move":
		if localMs < PhaseMs {
			e := easeOutCubic(localMs / PhaseMs)
			destinations := make(map[string]bool, len(step.Movements))
			for _, m := range step.Movements {
				destinations[cellKey(m.To.Row, m.To.Col)] = true
			}
			r.drawBoard(step.SlideBoard, l, destinations, 0, 1)
			for _, m := range step.Movements {
				fromX, fromY := l.center(m.From.Row, m.From.Col)
				toX, toY := l.center(m.To.Row, m.To.Col)
				x := fromX + (toX-fromX)*e
				y := fromY + (toY-fromY)*e
				r.drawTile(m.Value, x, y, l.Tile, 1)
			}
		} else if localMs < 2*PhaseMs && len(step.Spawns) > 0 {
			e := easeOutCubic((localMs - PhaseMs) / PhaseMs)
			scale := 1 + 0.1*(1-2*math.Abs(e-0.5))
			r.drawBoard(step.State.Board, l, spawnSet(step.Spawns), 0, 1)
			r.drawSpawns(step.Spawns, l, scale, e)
		} else {
			r.drawBoard(step.State.Board, l, nil, 0, 1)
		}
	default:
		r.drawBoard(step.State.Board, l, nil, 0, 1)
	}

	r.drawHUD(step)
	return r.img
}
