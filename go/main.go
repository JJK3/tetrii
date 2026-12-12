package main

import (
	"fmt"
	"os"
)

func main() {
	if err := runUI(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Screen coordinates: x grows right, y grows down.
// Used as a board position or as an offset from a piece's pivot.
type Point struct {
	x int
	y int
}

func (p Point) add(q Point) Point { return Point{p.x + q.x, p.y + q.y} }

// rotateCW turns an offset 90° clockwise (on screen) around the origin.
func (p Point) rotateCW() Point { return Point{-p.y, p.x} }

// Piece is a color, a board position for its pivot, and cell offsets
// relative to that pivot ({0,0} is the pivot itself).
// Values are immutable: every move returns a new Piece.
type Piece struct {
	color Color
	pos   Point
	cells [4]Point
	fixed bool // true for shapes that don't rotate (the square)
}

// Color of a piece/cell. Empty is the zero value (no block).
type Color int

const (
	Empty Color = iota
	Cyan
	Yellow
	Purple
	Green
	Red
	Blue
	Orange
)

var colorNames = [...]string{"Empty", "Cyan", "Yellow", "Purple", "Green", "Red", "Blue", "Orange"}

func (c Color) String() string {
	if c < 0 || int(c) >= len(colorNames) {
		return fmt.Sprintf("Color(%d)", int(c))
	}
	return colorNames[c]
}

func (pc Piece) shift(dx, dy int) Piece {
	pc.pos = pc.pos.add(Point{dx, dy})
	return pc
}

func (pc Piece) down() Piece  { return pc.shift(0, 1) }
func (pc Piece) left() Piece  { return pc.shift(-1, 0) }
func (pc Piece) right() Piece { return pc.shift(1, 0) }

// rotate turns the piece clockwise around its pivot.
func (pc Piece) rotate() Piece {
	if pc.fixed {
		return pc
	}
	for i, c := range pc.cells {
		pc.cells[i] = c.rotateCW()
	}
	return pc
}

// boardCells returns the absolute board positions the piece occupies.
func (pc Piece) boardCells() [4]Point {
	var out [4]Point
	for i, c := range pc.cells {
		out[i] = pc.pos.add(c)
	}
	return out
}

// Board is a grid of colors indexed grid[y][x]; Empty means no block.
type Board struct {
	grid [][]Color
}

func NewBoard(w, h int) Board {
	g := make([][]Color, h)
	for y := range g {
		g[y] = make([]Color, w)
	}
	return Board{g}
}

func (b Board) inBounds(p Point) bool {
	return p.y >= 0 && p.y < len(b.grid) && p.x >= 0 && p.x < len(b.grid[p.y])
}

// canFit reports whether every cell of p is on the board and empty.
func (b Board) canFit(p Piece) bool {
	for _, c := range p.boardCells() {
		if !b.inBounds(c) || b.grid[c.y][c.x] != Empty {
			return false
		}
	}
	return true
}

// isTouchingBottom reports whether p can't move down: some cell sits
// directly above a block or on the floor. Assumes p currently fits.
func (b Board) isTouchingBottom(p Piece) bool {
	return !b.canFit(p.down())
}
