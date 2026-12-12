package main

import "testing"

// horizontal I with pivot at second cell, placed at (4,0)
var iPiece = Piece{color: Cyan, pos: Point{4, 0}, cells: [4]Point{{0, 0}, {-1, 0}, {1, 0}, {2, 0}}}

func TestPieceMoves(t *testing.T) {
	cases := map[string]struct{ got, want Point }{
		"down":  {iPiece.down().pos, Point{4, 1}},
		"left":  {iPiece.left().pos, Point{3, 0}},
		"right": {iPiece.right().pos, Point{5, 0}},
	}
	for name, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %v want %v", name, c.got, c.want)
		}
	}
	if iPiece.down().cells != iPiece.cells {
		t.Errorf("move changed offsets")
	}
}

func TestPieceRotate(t *testing.T) {
	// clockwise -> vertical
	want := [4]Point{{0, 0}, {0, -1}, {0, 1}, {0, 2}}
	r := iPiece.rotate()
	if r.cells != want {
		t.Errorf("rotate: got %v want %v", r.cells, want)
	}
	if r.pos != iPiece.pos || r.color != iPiece.color {
		t.Errorf("rotate changed pos/color: %v", r)
	}
	// four rotations = identity
	p := iPiece
	for range 4 {
		p = p.rotate()
	}
	if p != iPiece {
		t.Errorf("4x rotate: got %v want %v", p, iPiece)
	}
	// original untouched (immutability)
	if iPiece.cells[1] != (Point{-1, 0}) {
		t.Errorf("original mutated: %v", iPiece)
	}
}

func TestBoardCells(t *testing.T) {
	want := [4]Point{{4, 0}, {3, 0}, {5, 0}, {6, 0}}
	if got := iPiece.boardCells(); got != want {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestCanFit(t *testing.T) {
	b := NewBoard(10, 20)
	if !b.canFit(iPiece) {
		t.Errorf("empty board: should fit")
	}
	if b.canFit(iPiece.rotate()) {
		t.Errorf("vertical at y=0 pokes above top: should not fit")
	}
	if b.canFit(iPiece.shift(4, 0)) {
		t.Errorf("past right wall: should not fit")
	}
	b.grid[0][5] = Red
	if b.canFit(iPiece) {
		t.Errorf("overlaps block: should not fit")
	}
}

func TestColorString(t *testing.T) {
	if got := Cyan.String(); got != "Cyan" {
		t.Errorf("got %q", got)
	}
	if got := Color(99).String(); got != "Color(99)" {
		t.Errorf("got %q", got)
	}
}

func TestIsTouchingBottom(t *testing.T) {
	b := NewBoard(10, 20)
	if b.isTouchingBottom(iPiece) {
		t.Errorf("open space below: should not touch")
	}
	b.grid[1][6] = Red // below rightmost cell (6,0)
	if !b.isTouchingBottom(iPiece) {
		t.Errorf("block below: should touch")
	}
	floor := NewBoard(10, 20)
	if !floor.isTouchingBottom(iPiece.shift(0, 19)) {
		t.Errorf("on floor: should touch")
	}
}
