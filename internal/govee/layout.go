package govee

// Layout describes where a device's segments physically sit, as a grid: columns
// side by side from left to right, rows from the bottom up. The H6046 is two
// columns of ten (one per bar); a strip is a single column. Cells without a
// segment are allowed, e.g. two bars of different lengths.
//
// Most effects think in columns, bottom to top ("fill this bar to 60%"), and
// use Column. Effects that work across the surface use At with Cols and Rows.
type Layout struct {
	Segments int  // frame length: how many segments a frame carries
	Wrap     bool // the last column sits next to the first, as on a round lamp

	grid    [][]int // grid[col][row] = segment index; noSegment for an empty cell
	columns [][]int // each column's segments bottom to top, empty cells dropped
}

const noSegment = -1

// Run is a contiguous run of segments in the frame, Start..Start+Count-1,
// ordered bottom to top.
type Run struct {
	Start, Count int
}

// RunsLayout lays out contiguous runs as side-by-side columns, left to right:
// light bars, strips, and the layout override in the config. Runs of different
// lengths leave the shorter columns' top cells empty.
func RunsLayout(segments int, runs ...Run) Layout {
	grid := make([][]int, len(runs))
	for c, r := range runs {
		grid[c] = make([]int, max(r.Count, 0))
		for i := range grid[c] {
			grid[c][i] = r.Start + i
		}
	}
	return newLayout(segments, false, grid)
}

// SingleRun is the layout of a plain strip: one column of n segments.
func SingleRun(n int) Layout {
	return RunsLayout(n, Run{Start: 0, Count: n})
}

// SerpentineLayout lays out a zigzag-wired grid of cols x rows: segment 0 is
// at the bottom right, the bottom row runs right to left, and each row above
// runs the opposite way to the one below. That's OpenRGB's description of the
// Table Lamp 2 (H6022); wrap marks a round device whose last column sits next
// to its first.
func SerpentineLayout(cols, rows int, wrap bool) Layout {
	grid := make([][]int, cols)
	for c := range grid {
		grid[c] = make([]int, rows)
		for r := range grid[c] {
			x := c // position along the row in wiring order
			if r%2 == 0 {
				x = cols - 1 - c // even rows run right to left
			}
			grid[c][r] = r*cols + x
		}
	}
	return newLayout(cols*rows, wrap, grid)
}

func newLayout(segments int, wrap bool, grid [][]int) Layout {
	rows := 0
	for _, col := range grid {
		rows = max(rows, len(col))
	}
	columns := make([][]int, len(grid))
	for c, col := range grid {
		// Pad short columns so At can index any row of any column.
		for len(col) < rows {
			col = append(col, noSegment)
		}
		grid[c] = col
		for _, seg := range col {
			if seg != noSegment {
				columns[c] = append(columns[c], seg)
			}
		}
	}
	return Layout{Segments: segments, Wrap: wrap, grid: grid, columns: columns}
}

// Cols is the number of columns.
func (l Layout) Cols() int { return len(l.grid) }

// Rows is the height of the tallest column.
func (l Layout) Rows() int {
	if len(l.grid) == 0 {
		return 0
	}
	return len(l.grid[0])
}

// At returns the segment at a column and row (row 0 is the bottom), or -1 when
// that cell is empty or outside the grid.
func (l Layout) At(col, row int) int {
	if col < 0 || col >= len(l.grid) || row < 0 || row >= len(l.grid[col]) {
		return noSegment
	}
	return l.grid[col][row]
}

// Column returns a column's segments from the bottom up, skipping empty
// cells. The slice is shared: don't modify it.
func (l Layout) Column(col int) []int {
	if col < 0 || col >= len(l.columns) {
		return nil
	}
	return l.columns[col]
}

// ReverseColumns returns a copy of the layout with each listed column's
// segments in reverse order, top to bottom, as for a piece mounted upside down.
// Empty cells stay at the top. The receiver is not modified.
func (l Layout) ReverseColumns(cols ...int) Layout {
	grid := make([][]int, len(l.grid))
	for c := range l.grid {
		grid[c] = append([]int(nil), l.columns[c]...)
	}
	for _, c := range cols {
		if c < 0 || c >= len(grid) {
			continue
		}
		col := grid[c]
		for i, j := 0, len(col)-1; i < j; i, j = i+1, j-1 {
			col[i], col[j] = col[j], col[i]
		}
	}
	return newLayout(l.Segments, l.Wrap, grid)
}

// Layout returns the physical layout for this controller's device. An explicit
// override set via WithLayout takes precedence over the model's catalog entry.
func (c *LANController) Layout() Layout {
	if c.layout != nil {
		return *c.layout
	}
	return LayoutFor(c.device.Model, c.segments)
}
