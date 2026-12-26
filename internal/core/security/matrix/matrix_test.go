package matrix

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateGrid_Dimensions(t *testing.T) {
	g, err := GenerateGrid()
	require.NoError(t, err)

	assert.Equal(t, GridSize, g.Rows)
	assert.Equal(t, GridSize, g.Cols)
	assert.Len(t, g.Cells, GridSize)
	for i, row := range g.Cells {
		assert.Len(t, row, GridSize, "row %d has wrong length", i)
	}
}

func TestGenerateGrid_AllCellsNonEmpty(t *testing.T) {
	g, err := GenerateGrid()
	require.NoError(t, err)

	for r, row := range g.Cells {
		for c, cell := range row {
			assert.NotEmpty(t, cell, "cell [%d][%d] is empty", r, c)
		}
	}
}

func TestGenerateGrid_UniqueIDs(t *testing.T) {
	ids := make(map[string]struct{})
	for i := 0; i < 20; i++ {
		g, err := GenerateGrid()
		require.NoError(t, err)
		_, duplicate := ids[g.ID]
		assert.False(t, duplicate, "duplicate grid ID on iteration %d", i)
		ids[g.ID] = struct{}{}
	}
}

func TestDerivePasscode_CorrectExtraction(t *testing.T) {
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

	positions := []Position{
		{Row: 0, Col: 0}, // A
		{Row: 1, Col: 2}, // H
		{Row: 4, Col: 4}, // Y
		{Row: 2, Col: 3}, // N
	}

	result, err := g.DerivePasscode(positions)
	require.NoError(t, err)
	assert.Equal(t, "AHYN", result)
}

func TestDerivePasscode_OrderMatters(t *testing.T) {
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

	pos1 := []Position{{0, 0}, {0, 1}, {0, 2}, {0, 3}}
	pos2 := []Position{{0, 3}, {0, 2}, {0, 1}, {0, 0}}

	r1, _ := g.DerivePasscode(pos1)
	r2, _ := g.DerivePasscode(pos2)
	assert.NotEqual(t, r1, r2, "reversing position order must produce a different passcode")
}

func TestDerivePasscode_OutOfBounds(t *testing.T) {
	g := &Grid{Rows: 5, Cols: 5, Cells: make([][]string, 5)}
	for i := range g.Cells {
		g.Cells[i] = make([]string, 5)
	}

	cases := [][]Position{
		{{Row: -1, Col: 0}, {0, 0}, {0, 0}, {0, 0}},
		{{Row: 5, Col: 0}, {0, 0}, {0, 0}, {0, 0}},
		{{Row: 0, Col: -1}, {0, 0}, {0, 0}, {0, 0}},
		{{Row: 0, Col: 5}, {0, 0}, {0, 0}, {0, 0}},
	}

	for _, positions := range cases {
		_, err := g.DerivePasscode(positions)
		assert.ErrorIs(t, err, ErrInvalidPositions)
	}
}

func TestDerivePasscode_TooFewPositions(t *testing.T) {
	g := &Grid{Rows: 5, Cols: 5, Cells: make([][]string, 5)}
	for i := range g.Cells {
		g.Cells[i] = []string{"A", "B", "C", "D", "E"}
	}

	_, err := g.DerivePasscode([]Position{{0, 0}})
	assert.ErrorIs(t, err, ErrInvalidPositions)
}

func TestDerivePasscode_ExactlyMinPositions(t *testing.T) {
	g := &Grid{Rows: 5, Cols: 5, Cells: make([][]string, 5)}
	for i := range g.Cells {
		g.Cells[i] = []string{"A", "B", "C", "D", "E"}
	}

	positions := make([]Position, MinPositions)
	for i := range positions {
		positions[i] = Position{Row: 0, Col: i % 5}
	}

	_, err := g.DerivePasscode(positions)
	assert.NoError(t, err)
}
