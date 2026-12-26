package matrix

import "testing"

// FuzzDerivePasscode fuzzes row/col pairs against a fixed grid. DerivePasscode
// must never panic — any out-of-bounds coordinate must return ErrInvalidPositions.
func FuzzDerivePasscode(f *testing.F) {
	f.Add(0, 0, 1, 1, 2, 2, 3, 3)
	f.Add(-1, 0, 0, -1, 5, 5, 100, -100)
	f.Add(0, 0, 0, 0, 0, 0, 0, 0)

	g := &Grid{
		Rows: 5, Cols: 5,
		Cells: [][]string{
			{"A", "B", "C", "D", "E"},
			{"F", "G", "H", "I", "J"},
			{"K", "L", "M", "N", "O"},
			{"P", "Q", "R", "S", "T"},
			{"U", "V", "W", "X", "Y"},
		},
	}

	f.Fuzz(func(t *testing.T, r1, c1, r2, c2, r3, c3, r4, c4 int) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("DerivePasscode panicked on positions (%d,%d)(%d,%d)(%d,%d)(%d,%d): %v",
					r1, c1, r2, c2, r3, c3, r4, c4, r)
			}
		}()
		positions := []Position{
			{Row: r1, Col: c1}, {Row: r2, Col: c2}, {Row: r3, Col: c3}, {Row: r4, Col: c4},
		}
		_, _ = g.DerivePasscode(positions)
	})
}
