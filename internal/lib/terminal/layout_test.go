package terminal

import "testing"

func TestGoldenRatioLayout(t *testing.T) {
	const width, height = 80, 24

	for n := 0; n <= 6; n++ {
		rects := layout(GoldenRatio, width, height, n)
		if len(rects) != n {
			t.Fatalf("n=%d: got %d rects, want %d", n, len(rects), n)
		}
		checkLayout(t, rects, width, height)
	}
}

func TestMaxFitLayout(t *testing.T) {
	const width, height = 80, 24

	for n := 0; n <= 9; n++ {
		rects := layout(MaxFit, width, height, n)
		if len(rects) != n {
			t.Fatalf("n=%d: got %d rects, want %d", n, len(rects), n)
		}
		checkLayout(t, rects, width, height)
	}
}

func TestGoldenRatioShapes(t *testing.T) {
	rects := layout(GoldenRatio, 80, 24, 4)

	// Terminal 1 occupies the left half over the full height.
	if got := rects[0]; got != (rect{X: 0, Y: 0, W: 40, H: 24}) {
		t.Fatalf("pane 1 = %+v", got)
	}
	// Terminal 2 occupies the upper half of the right half.
	if got := rects[1]; got != (rect{X: 40, Y: 0, W: 40, H: 12}) {
		t.Fatalf("pane 2 = %+v", got)
	}
	// Terminals 3 and 4 split the lower half of the right half in two.
	if got := rects[2]; got != (rect{X: 40, Y: 12, W: 20, H: 12}) {
		t.Fatalf("pane 3 = %+v", got)
	}
	if got := rects[3]; got != (rect{X: 60, Y: 12, W: 20, H: 12}) {
		t.Fatalf("pane 4 = %+v", got)
	}
}

func TestSplitSize(t *testing.T) {
	tests := []struct {
		size       int
		keep, rest int
	}{
		{size: 1, keep: 1, rest: 0},
		{size: 2, keep: 1, rest: 1},
		{size: 3, keep: 2, rest: 1},
		{size: 4, keep: 2, rest: 2},
		{size: 5, keep: 3, rest: 2},
		{size: 80, keep: 40, rest: 40},
	}

	for _, tt := range tests {
		keep, rest := splitSize(tt.size)
		if keep != tt.keep || rest != tt.rest {
			t.Errorf("splitSize(%d) = (%d, %d), want (%d, %d)", tt.size, keep, rest, tt.keep, tt.rest)
		}
	}
}

func TestMaxFitShapes(t *testing.T) {
	tests := []struct {
		name string
		n    int
		want []rect
	}{
		{
			name: "one",
			n:    1,
			want: []rect{{X: 0, Y: 0, W: 80, H: 24}},
		},
		{
			name: "two",
			n:    2,
			want: []rect{
				{X: 0, Y: 0, W: 40, H: 24},
				{X: 40, Y: 0, W: 40, H: 24},
			},
		},
		{
			name: "three",
			n:    3,
			want: []rect{
				{X: 0, Y: 0, W: 40, H: 12},
				{X: 40, Y: 0, W: 40, H: 12},
				{X: 0, Y: 12, W: 80, H: 12},
			},
		},
		{
			name: "four",
			n:    4,
			want: []rect{
				{X: 0, Y: 0, W: 40, H: 12},
				{X: 40, Y: 0, W: 40, H: 12},
				{X: 0, Y: 12, W: 40, H: 12},
				{X: 40, Y: 12, W: 40, H: 12},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := layout(MaxFit, 80, 24, tt.n)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d rects, want %d", len(got), len(tt.want))
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("rect %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestLayoutSmallSizes(t *testing.T) {
	sizes := [][2]int{{1, 1}, {2, 1}, {1, 2}, {3, 3}, {5, 2}}

	for _, size := range sizes {
		width, height := size[0], size[1]
		for n := 1; n <= 5; n++ {
			for _, str := range []Strategy{GoldenRatio, MaxFit} {
				rects := layout(str, width, height, n)
				if len(rects) != n {
					t.Fatalf("strategy=%d size=%dx%d n=%d: got %d rects", str, width, height, n, len(rects))
				}
				checkLayout(t, rects, width, height)
			}
		}
	}
}

func TestRectContains(t *testing.T) {
	r := rect{X: 10, Y: 5, W: 4, H: 2}

	inside := []struct{ x, y int }{{10, 5}, {13, 5}, {10, 6}, {13, 6}}
	for _, p := range inside {
		if !r.contains(p.x, p.y) {
			t.Errorf("Contains(%d, %d) = false, want true", p.x, p.y)
		}
	}

	outside := []struct{ x, y int }{{9, 5}, {14, 5}, {10, 4}, {10, 7}}
	for _, p := range outside {
		if r.contains(p.x, p.y) {
			t.Errorf("Contains(%d, %d) = true, want false", p.x, p.y)
		}
	}
}

// checkLayout verifies that the rectangles stay on screen,
// do not overlap, and fully cover it.
func checkLayout(t *testing.T, rects []rect, width, height int) {
	t.Helper()

	if len(rects) == 0 {
		return
	}

	owner := make([][]int, height)
	for y := range owner {
		owner[y] = make([]int, width)
		for x := range owner[y] {
			owner[y][x] = -1
		}
	}

	for i, r := range rects {
		if r.X < 0 || r.Y < 0 || r.W < 0 || r.H < 0 {
			t.Fatalf("rect %d has negative size: %+v", i, r)
		}
		if r.X+r.W > width || r.Y+r.H > height {
			t.Fatalf("rect %d goes out of bounds %dx%d: %+v", i, width, height, r)
		}

		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if owner[y][x] != -1 {
					t.Fatalf("rect %d overlaps rect %d at (%d, %d)", i, owner[y][x], x, y)
				}
				owner[y][x] = i
			}
		}
	}

	for y := range height {
		for x := range width {
			if owner[y][x] == -1 {
				t.Fatalf("cell (%d, %d) is not covered by any rect", x, y)
			}
		}
	}
}
