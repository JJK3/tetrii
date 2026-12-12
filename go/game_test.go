package main

import (
	"math/rand/v2"
	"testing"
	"time"
)

func testGame() *Game { return NewGame(10, 20, rand.New(rand.NewPCG(1, 2))) }

func TestClearLines(t *testing.T) {
	b := NewBoard(3, 4)
	b.grid[1] = []Color{Red, Empty, Red}
	b.grid[2] = []Color{Red, Red, Red}
	b.grid[3] = []Color{Blue, Blue, Blue}
	if n := b.clearLines(); n != 2 {
		t.Fatalf("cleared %d want 2", n)
	}
	want := [][]Color{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}, {Red, Empty, Red}}
	for y := range want {
		for x := range want[y] {
			if b.grid[y][x] != want[y][x] {
				t.Fatalf("grid %v want %v", b.grid, want)
			}
		}
	}
}

func TestSpawnFitsAllShapes(t *testing.T) {
	g := testGame()
	for _, s := range shapes {
		g.next = s
		g.spawn()
		if g.gameOver {
			t.Errorf("%v: spawn didn't fit", s.color)
		}
	}
}

func TestSquareDoesNotRotate(t *testing.T) {
	o := shapes[1]
	if o.rotate() != o {
		t.Errorf("square rotated")
	}
}

func TestDropLocksAndSpawns(t *testing.T) {
	g := testGame()
	p := g.piece
	land := g.ghost()
	g.Drop()
	for _, c := range land.boardCells() {
		if g.board.grid[c.y][c.x] != p.color {
			t.Errorf("cell %v not locked", c)
		}
	}
	if g.piece.pos.y > 1 {
		t.Errorf("new piece not at top: %v", g.piece.pos)
	}
}

func TestDropClearsLineAndScores(t *testing.T) {
	g := testGame()
	bottom := g.board.height() - 1
	for x := range g.board.width() {
		g.board.grid[bottom][x] = Red
	}
	// leave a 4-wide gap at x=3..6 for an I piece
	for x := 3; x <= 6; x++ {
		g.board.grid[bottom][x] = Empty
	}
	g.piece = shapes[0]
	g.piece.pos = Point{4, 0} // cells x=3..6
	g.Drop()
	if len(g.clearing) != 1 || g.clearing[0] != bottom {
		t.Fatalf("clearing=%v want [%d]", g.clearing, bottom)
	}
	g.Left() // ignored while clearing
	g.Update(clearDelay - time.Millisecond)
	if g.lines != 0 {
		t.Fatalf("cleared before delay")
	}
	g.Update(time.Millisecond)
	if g.lines != 1 || g.score != lineScores[1] {
		t.Errorf("lines=%d score=%d", g.lines, g.score)
	}
	for _, c := range g.board.grid[bottom] {
		if c != Empty {
			t.Fatalf("bottom row not cleared: %v", g.board.grid[bottom])
		}
	}
}

func TestGameOverWhenSpawnBlocked(t *testing.T) {
	g := testGame()
	for x := range g.board.width() {
		g.board.grid[0][x] = Red
		g.board.grid[1][x] = Red
	}
	g.spawn()
	if !g.gameOver {
		t.Errorf("expected game over")
	}
	before := g.piece
	g.Left()
	g.Drop()
	if g.piece != before {
		t.Errorf("moves after game over changed piece")
	}
}

func TestRotateKicksOffWall(t *testing.T) {
	g := testGame()
	g.piece = shapes[0].rotate() // vertical I
	g.piece.pos = Point{0, 5}
	g.Rotate() // horizontal would poke out at x=-1, needs kick right
	if !g.board.canFit(g.piece) || g.piece.cells != shapes[0].rotate().rotate().cells {
		t.Errorf("kick failed: %v", g.piece)
	}
}

// landed returns a game whose piece rests on the floor.
func landed() *Game {
	g := testGame()
	g.piece = g.ghost()
	return g
}

func TestLockDelay(t *testing.T) {
	g := landed()
	p := g.piece
	g.Update(lockDelay - time.Millisecond)
	if g.piece != p {
		t.Fatalf("locked before delay")
	}
	g.Update(time.Millisecond)
	if g.piece == p {
		t.Fatalf("didn't lock after delay")
	}
}

func TestSoftDropDoesNotLock(t *testing.T) {
	g := landed()
	p := g.piece
	g.Down()
	if g.piece != p {
		t.Fatalf("soft drop on floor changed piece")
	}
}

func TestMoveResetsLockTimer(t *testing.T) {
	g := landed()
	g.Update(lockDelay - time.Millisecond)
	g.Left()
	p := g.piece
	g.Update(lockDelay - time.Millisecond)
	if g.piece != p {
		t.Fatalf("locked despite move reset")
	}
}

func TestLockResetsCapped(t *testing.T) {
	g := landed()
	for i := range maxLockResets + 1 {
		g.Update(lockDelay / 2)
		if i%2 == 0 {
			g.Left()
		} else {
			g.Right()
		}
	}
	g.Update(lockDelay)
	if g.lockResets != 0 {
		t.Fatalf("expected lock after resets exhausted, resets=%d", g.lockResets)
	}
}

func TestGravity(t *testing.T) {
	g := testGame()
	y := g.piece.pos.y
	g.Update(g.GravityInterval() - time.Millisecond)
	if g.piece.pos.y != y {
		t.Fatalf("fell early")
	}
	g.Update(time.Millisecond)
	if g.piece.pos.y != y+1 {
		t.Fatalf("didn't fall")
	}
}
