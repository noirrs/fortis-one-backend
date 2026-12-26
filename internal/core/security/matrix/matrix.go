package matrix

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	charset = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	GridTTL      = 5 * time.Minute
	GridSize     = 5 // 5x5 grid
	MinPositions = 4
)

var (
	ErrGridExpired      = errors.New("matrix: grid session has expired")
	ErrGridNotFound     = errors.New("matrix: grid not found")
	ErrInvalidPositions = errors.New("matrix: positions out of bounds or fewer than minimum required")
)

// Position is a zero-indexed row/column coordinate in a Grid.
type Position struct {
	Row int `json:"row" bson:"row"`
	Col int `json:"col" bson:"col"`
}

// timeNow is a package-level hook so tests can freeze time.
var timeNow = time.Now

// Grid is a one-time challenge grid. ExpiresAt is included in JSON so
// RedisGridStore can round-trip it through Redis.
type Grid struct {
	ID        string     `json:"id"`
	Rows      int        `json:"rows"`
	Cols      int        `json:"cols"`
	Cells     [][]string `json:"cells"`
	ExpiresAt time.Time  `json:"expiresAt"`
}

// GenerateGrid creates a GridSize×GridSize grid filled with cryptographically
// random characters, assigns it a UUID, and sets an expiry of GridTTL from now.
func GenerateGrid() (*Grid, error) {
	cells := make([][]string, GridSize) // represent rows and each row is a slice of strings (columns)
	for r := range cells {
		cells[r] = make([]string, GridSize)
		for c := range cells[r] {
			ch, err := randomChar()
			if err != nil {
				return nil, err
			}
			cells[r][c] = ch
		}
	}

	return &Grid{
		ID:        uuid.New().String(),
		Rows:      GridSize,
		Cols:      GridSize,
		Cells:     cells, // [row1[], row2[], ...] and each row is [col1, col2, ...] overall: [ [row1col1, row1col2, ...], [row2col1, row2col2, ...], ... ]
		ExpiresAt: timeNow().Add(GridTTL),
	}, nil
}

func randomChar() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
	if err != nil {
		return "", err
	}
	return string(charset[n.Int64()]), nil
}

// DerivePasscode concatenates the characters at each position in order.
// All positions must be within bounds and at least MinPositions must be given.
// Position order is significant — do not sort or deduplicate.
func (g *Grid) DerivePasscode(positions []Position) (string, error) {
	if len(positions) < MinPositions {
		return "", ErrInvalidPositions
	}
	var sb strings.Builder
	for _, p := range positions {
		if p.Row < 0 || p.Row >= g.Rows || p.Col < 0 || p.Col >= g.Cols { // validate each position is within the grid bounds
			return "", ErrInvalidPositions
		}
		sb.WriteString(g.Cells[p.Row][p.Col])
	}
	return sb.String(), nil
} // position info comes from root passcode's stored grid positions
