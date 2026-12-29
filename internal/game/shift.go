package game

type Position struct {
	Row int `json:"row"`
	Col int `json:"col"`
}

type Movement struct {
	From  Position `json:"from"`
	To    Position `json:"to"`
	Value uint64   `json:"value"`
	Merge bool     `json:"merge"`
}

type Spawn struct {
	Row   int    `json:"row"`
	Col   int    `json:"col"`
	Value uint64 `json:"value"`
}

type lineMove struct {
	from1, from2, to int
	value, newValue  uint8
	merge            bool
}

func shiftLine(tiles []uint8) ([]uint8, []lineMove) {
	line := append([]uint8(nil), tiles...)
	var moves []lineMove
	empty := -1

	for i := 0; i < len(line); i++ {
		value := line[i]
		switch {
		case value == 0:
			if empty == -1 {
				empty = i
			}
		default:
			if j := findMatch(line, i); j != -1 {
				to := i
				if empty != -1 {
					to = empty
				}
				moves = append(moves, lineMove{
					from1: i, from2: j, to: to,
					value: value, newValue: value + 1, merge: true,
				})
				line[i] = 0
				line[j] = 0
				line[to] = value + 1
				empty = to + 1
			} else if empty != -1 {
				to := empty
				moves = append(moves, lineMove{
					from1: i, to: to, value: value,
				})
				line[i] = 0
				line[to] = value
				empty = to + 1
			}
		}
	}

	return line, moves
}

func findMatch(tiles []uint8, i int) int {
	want := tiles[i]
	for j := i + 1; j < len(tiles); j++ {
		if tiles[j] != 0 {
			if tiles[j] == want {
				return j
			}
			return -1
		}
	}
	return -1
}

func shiftCells(cells []uint8, rows, cols int, dir Direction) ([]uint8, []Movement, uint8) {
	out := append([]uint8(nil), cells...)
	var moves []Movement
	var maxMerge uint8

	appendMove := func(m lineMove, at func(int) Position) {
		if m.merge {
			if m.newValue > maxMerge {
				maxMerge = m.newValue
			}
			moves = append(moves,
				Movement{From: at(m.from1), To: at(m.to), Value: tileValue(m.value), Merge: true},
				Movement{From: at(m.from2), To: at(m.to), Value: tileValue(m.value), Merge: true},
			)
			return
		}
		moves = append(moves, Movement{From: at(m.from1), To: at(m.to), Value: tileValue(m.value)})
	}

	switch dir {
	case Up:
		line := make([]uint8, rows)
		for c := 0; c < cols; c++ {
			for r := 0; r < rows; r++ {
				line[r] = cells[r*cols+c]
			}
			shifted, lm := shiftLine(line)
			for r := 0; r < rows; r++ {
				out[r*cols+c] = shifted[r]
			}
			at := func(r int) Position { return Position{Row: r, Col: c} }
			for _, m := range lm {
				appendMove(m, at)
			}
		}
	case Down:
		line := make([]uint8, rows)
		for c := 0; c < cols; c++ {
			for i := 0; i < rows; i++ {
				line[i] = cells[(rows-1-i)*cols+c]
			}
			shifted, lm := shiftLine(line)
			for i := 0; i < rows; i++ {
				out[(rows-1-i)*cols+c] = shifted[i]
			}
			at := func(i int) Position { return Position{Row: rows - 1 - i, Col: c} }
			for _, m := range lm {
				appendMove(m, at)
			}
		}
	case Left:
		line := make([]uint8, cols)
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				line[c] = cells[r*cols+c]
			}
			shifted, lm := shiftLine(line)
			for c := 0; c < cols; c++ {
				out[r*cols+c] = shifted[c]
			}
			at := func(c int) Position { return Position{Row: r, Col: c} }
			for _, m := range lm {
				appendMove(m, at)
			}
		}
	case Right:
		line := make([]uint8, cols)
		for r := 0; r < rows; r++ {
			for i := 0; i < cols; i++ {
				line[i] = cells[r*cols+(cols-1-i)]
			}
			shifted, lm := shiftLine(line)
			for i := 0; i < cols; i++ {
				out[r*cols+(cols-1-i)] = shifted[i]
			}
			at := func(i int) Position { return Position{Row: r, Col: cols - 1 - i} }
			for _, m := range lm {
				appendMove(m, at)
			}
		}
	}

	return out, moves, maxMerge
}
