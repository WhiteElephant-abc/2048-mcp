package replay

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/image/font"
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

type spriteKey struct {
	value uint64
	size  int
}

type Renderer struct {
	width     int
	height    int
	theme     Theme
	img       *image.RGBA
	target    *image.RGBA
	bg        color.NRGBA
	empty     color.NRGBA
	hudFg     color.NRGBA
	hudMuted  color.NRGBA
	regular   *opentype.Font
	bold      *opentype.Font
	faces     map[faceKey]font.Face
	ras       *vector.Rasterizer
	colors    map[uint64]tileColor
	sprites   map[spriteKey]*image.RGBA
	bgSlots   *image.RGBA
	bgRows    int
	bgCols    int
	step      *Step
	layout    Layout
	slideBase *image.RGBA
	spawnBase *image.RGBA
	finalBase *image.RGBA
}

func NewRenderer(width, height int, theme Theme) (*Renderer, error) {
	regular, err := loadSystemFont("Sans")
	if err != nil {
		return nil, err
	}
	bold, err := loadSystemFont("Sans:bold")
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	return &Renderer{
		width:    width,
		height:   height,
		theme:    theme,
		img:      img,
		target:   img,
		bg:       parseHex(theme.Board),
		empty:    parseHex(theme.Empty),
		hudFg:    parseHex(theme.HudFg),
		hudMuted: parseHex(theme.HudMuted),
		regular:  regular,
		bold:     bold,
		faces:    make(map[faceKey]font.Face),
		ras:      vector.NewRasterizer(1, 1),
		colors:   make(map[uint64]tileColor),
		sprites:  make(map[spriteKey]*image.RGBA),
	}, nil
}

func loadSystemFont(pattern string) (*opentype.Font, error) {
	out, err := exec.Command("fc-match", "-f", "%{file}\n%{index}\n", pattern).Output()
	if err != nil {
		return nil, fmt.Errorf("fc-match %s: %w", pattern, err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return nil, fmt.Errorf("fc-match %s: unexpected output", pattern)
	}
	path := strings.TrimSpace(lines[0])
	index, err := strconv.Atoi(strings.TrimSpace(lines[1]))
	if err != nil {
		return nil, fmt.Errorf("fc-match %s index: %w", pattern, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	collection, err := opentype.ParseCollection(data)
	if err != nil {
		return nil, err
	}
	loaded, err := collection.Font(index)
	if err != nil {
		return nil, err
	}
	return loaded, nil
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

func hudScale(height int) float64 {
	scale := float64(height) / 720
	if scale < 0.75 {
		return 0.75
	}
	return scale
}

func ComputeLayout(width, height, cols, rows int) Layout {
	stageW := float64(width)
	hudHeight := HudHeight * hudScale(height)
	stageH := math.Max(float64(height)-hudHeight, 1)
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
		OriginY: hudHeight + (stageH-boardH)/2,
	}
}

func (l Layout) center(row, col int) (float64, float64) {
	x := l.OriginX + l.Gap + float64(col)*(l.Tile+l.Gap) + l.Tile/2
	y := l.OriginY + l.Gap + float64(row)*(l.Tile+l.Gap) + l.Tile/2
	return x, y
}

func hudPadding(width float64) float64 {
	return clamp(width*0.022, 14, 30)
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
		Dst:  r.target,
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
	bounds := r.target.Bounds()
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	x1 := int(math.Ceil(x + w))
	y1 := int(math.Ceil(y + h))
	if x0 < bounds.Min.X {
		x0 = bounds.Min.X
	}
	if y0 < bounds.Min.Y {
		y0 = bounds.Min.Y
	}
	if x1 > bounds.Max.X {
		x1 = bounds.Max.X
	}
	if y1 > bounds.Max.Y {
		y1 = bounds.Max.Y
	}
	if x1 <= x0 || y1 <= y0 {
		return
	}

	z := r.ras
	z.Reset(x1-x0, y1-y0)
	z.DrawOp = draw.Over
	roundRectPath(z, float32(x-float64(x0)), float32(y-float64(y0)), float32(w), float32(h), float32(radius))
	z.Draw(r.target, image.Rect(x0, y0, x1, y1), image.NewUniform(col), image.Point{})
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

func (r *Renderer) drawTileRaw(value uint64, cx, cy, size, alpha float64) {
	if value == 0 || size <= 0 || alpha <= 0 {
		return
	}
	tc := r.tileColor(value)
	r.fillRoundRect(cx-size/2, cy-size/2, size, size, size/20, withAlpha(tc.bg, alpha))
	r.drawText(strconv.FormatUint(value, 10), cx, cy, size/4, true, withAlpha(tc.fg, alpha), "center")
}

func (r *Renderer) sprite(value uint64, size int) *image.RGBA {
	if size < 1 {
		size = 1
	}
	key := spriteKey{value: value, size: size}
	if s, ok := r.sprites[key]; ok {
		return s
	}
	s := image.NewRGBA(image.Rect(0, 0, size, size))
	oldTarget := r.target
	r.target = s
	r.drawTileRaw(value, float64(size)/2, float64(size)/2, float64(size), 1)
	r.target = oldTarget
	r.sprites[key] = s
	return s
}

func drawSprite(dst *image.RGBA, sprite *image.RGBA, left, top int, alpha uint8) {
	if sprite == nil || alpha == 0 {
		return
	}
	size := sprite.Rect.Dx()
	rect := image.Rect(left, top, left+size, top+size)
	if alpha == 255 {
		draw.Draw(dst, rect, sprite, image.Point{}, draw.Over)
		return
	}
	draw.DrawMask(dst, rect, sprite, image.Point{}, image.NewUniform(color.Alpha{A: alpha}), image.Point{}, draw.Over)
}

func (r *Renderer) drawSlots(l Layout) {
	for row := 0; row < l.Rows; row++ {
		for col := 0; col < l.Cols; col++ {
			cx, cy := l.center(row, col)
			r.fillRoundRect(cx-l.Tile/2, cy-l.Tile/2, l.Tile, l.Tile, l.Tile/20, r.empty)
		}
	}
}

func (r *Renderer) drawStaticBoard(dst *image.RGBA, board [][]uint64, l Layout, skip map[string]bool) {
	r.target = dst
	tilePx := int(math.Round(l.Tile))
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
			left := int(math.Round(cx - float64(tilePx)/2))
			top := int(math.Round(cy - float64(tilePx)/2))
			drawSprite(dst, r.sprite(value, tilePx), left, top, 255)
		}
	}
}

func (r *Renderer) drawMoving(step *Step, l Layout, eased float64) {
	tilePx := int(math.Round(l.Tile))
	for _, m := range step.Movements {
		fromX, fromY := l.center(m.From.Row, m.From.Col)
		toX, toY := l.center(m.To.Row, m.To.Col)
		x := fromX + (toX-fromX)*eased
		y := fromY + (toY-fromY)*eased
		left := int(math.Round(x - float64(tilePx)/2))
		top := int(math.Round(y - float64(tilePx)/2))
		drawSprite(r.target, r.sprite(m.Value, tilePx), left, top, 255)
	}
}

func (r *Renderer) drawSpawns(spawns []game.Spawn, l Layout, scale, alpha float64) {
	if alpha <= 0 {
		return
	}
	alphaByte := uint8(math.Round(clamp(alpha, 0, 1) * 255))
	size := int(math.Round(l.Tile * scale))
	if size < 1 {
		size = 1
	}
	for _, s := range spawns {
		if s.Row < 0 || s.Row >= l.Rows || s.Col < 0 || s.Col >= l.Cols {
			continue
		}
		cx, cy := l.center(s.Row, s.Col)
		left := int(math.Round(cx - float64(size)/2))
		top := int(math.Round(cy - float64(size)/2))
		drawSprite(r.target, r.sprite(s.Value, size), left, top, alphaByte)
	}
}

func cellKey(row, col int) string {
	return strconv.Itoa(row) + "," + strconv.Itoa(col)
}

func destinationSet(movements []game.Movement) map[string]bool {
	set := make(map[string]bool, len(movements))
	for _, m := range movements {
		set[cellKey(m.To.Row, m.To.Col)] = true
	}
	return set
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

func (r *Renderer) drawHUD(step *Step) {
	width := float64(r.width)
	scale := hudScale(r.height)
	midY := HudHeight * scale / 2
	padding := hudPadding(width) * scale

	r.drawText("分数", padding, midY, 12*scale, true, r.hudMuted, "left")
	labelWidth := r.textWidth("分数", 12*scale, true)
	r.drawText(strconv.FormatUint(step.State.Score, 10), padding+labelWidth+8*scale, midY, 23*scale, true, r.hudFg, "left")
	r.drawText("2048", width/2, midY, 15*scale, true, r.hudFg, "center")

	status := "进行中"
	statusColor := r.hudMuted
	if step.State.Finished {
		status = "游戏结束"
		statusColor = r.hudFg
	} else if step.State.TargetReached {
		status = "已达标"
	}
	rightEdge := width - padding
	r.drawText(status, rightEdge, midY, 12*scale, true, statusColor, "right")
}

const (
	baseSlide = iota
	baseSpawn
	baseFinal
)

func (r *Renderer) prepareStep(step *Step) {
	if r.step == step {
		return
	}
	r.step = step
	r.layout = ComputeLayout(r.width, r.height, step.State.Config.Cols, step.State.Config.Rows)
	r.slideBase = nil
	r.spawnBase = nil
	r.finalBase = nil
	r.ensureBgSlots(r.layout)
}

func (r *Renderer) ensureBgSlots(l Layout) {
	if r.bgSlots != nil && r.bgRows == l.Rows && r.bgCols == l.Cols {
		return
	}
	base := image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	r.target = base
	draw.Draw(base, base.Bounds(), image.NewUniform(r.bg), image.Point{}, draw.Src)
	r.drawSlots(l)
	r.bgSlots = base
	r.bgRows = l.Rows
	r.bgCols = l.Cols
}

func (r *Renderer) base(kind int) *image.RGBA {
	var slot **image.RGBA
	switch kind {
	case baseSlide:
		slot = &r.slideBase
	case baseSpawn:
		slot = &r.spawnBase
	default:
		slot = &r.finalBase
	}
	if *slot != nil {
		return *slot
	}

	base := image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	copy(base.Pix, r.bgSlots.Pix)
	switch kind {
	case baseSlide:
		r.drawStaticBoard(base, r.step.SlideBoard, r.layout, destinationSet(r.step.Movements))
	case baseSpawn:
		r.drawStaticBoard(base, r.step.State.Board, r.layout, spawnSet(r.step.Spawns))
	default:
		r.drawStaticBoard(base, r.step.State.Board, r.layout, nil)
	}
	r.target = base
	r.drawHUD(r.step)
	*slot = base
	return base
}

func (r *Renderer) Draw(step *Step, localMs float64) *image.RGBA {
	r.prepareStep(step)
	if localMs < 0 {
		localMs = 0
	}
	l := r.layout

	switch step.Type {
	case "new_game":
		if localMs < PhaseMs {
			base := r.base(baseSpawn)
			copy(r.img.Pix, base.Pix)
			r.target = r.img
			e := easeOutCubic(localMs / PhaseMs)
			scale := 1 + 0.1*(1-2*math.Abs(e-0.5))
			r.drawSpawns(step.Spawns, l, scale, e)
			return r.img
		}
		return r.base(baseFinal)
	case "move":
		if localMs < PhaseMs {
			base := r.base(baseSlide)
			copy(r.img.Pix, base.Pix)
			r.target = r.img
			e := easeOutCubic(localMs / PhaseMs)
			r.drawMoving(step, l, e)
			return r.img
		}
		if localMs < 2*PhaseMs && len(step.Spawns) > 0 {
			base := r.base(baseSpawn)
			copy(r.img.Pix, base.Pix)
			r.target = r.img
			e := easeOutCubic((localMs - PhaseMs) / PhaseMs)
			scale := 1 + 0.1*(1-2*math.Abs(e-0.5))
			r.drawSpawns(step.Spawns, l, scale, e)
			return r.img
		}
		return r.base(baseFinal)
	default:
		return r.base(baseFinal)
	}
}
