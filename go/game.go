package main

import (
	"math/rand/v2"
	"time"
)

// shapes are the seven 4-cell pieces, offsets around a {0,0} pivot.
var shapes = []Piece{
	{color: Cyan, cells: [4]Point{{-1, 0}, {0, 0}, {1, 0}, {2, 0}}},               // I
	{color: Yellow, cells: [4]Point{{0, 0}, {1, 0}, {0, 1}, {1, 1}}, fixed: true}, // O
	{color: Purple, cells: [4]Point{{-1, 0}, {0, 0}, {1, 0}, {0, -1}}},            // T
	{color: Green, cells: [4]Point{{-1, 0}, {0, 0}, {0, -1}, {1, -1}}},            // S
	{color: Red, cells: [4]Point{{-1, -1}, {0, -1}, {0, 0}, {1, 0}}},              // Z
	{color: Blue, cells: [4]Point{{-1, -1}, {-1, 0}, {0, 0}, {1, 0}}},             // J
	{color: Orange, cells: [4]Point{{1, -1}, {-1, 0}, {0, 0}, {1, 0}}},            // L
}

// lineScores[n] is the score for clearing n rows at once.
var lineScores = [...]int{0, 10, 25, 40, 55}

const (
	lockDelay     = 500 * time.Millisecond // time resting on something before locking
	maxLockResets = 15                     // moves that may restart the lock timer
	clearDelay    = 450 * time.Millisecond // pause while full rows animate away
)

// kicks are the horizontal nudges tried when a rotation doesn't fit in place.
var kicks = []int{0, -1, 1, -2, 2}

func (b Board) width() int  { return len(b.grid[0]) }
func (b Board) height() int { return len(b.grid) }

// lock writes p's color into the grid. Cells off the board are ignored.
func (b Board) lock(p Piece) {
	for _, c := range p.boardCells() {
		if b.inBounds(c) {
			b.grid[c.y][c.x] = p.color
		}
	}
}

func (b Board) isRowFull(y int) bool {
	for _, c := range b.grid[y] {
		if c == Empty {
			return false
		}
	}
	return true
}

// clearLines removes full rows, shifts rows above down, returns count.
func (b Board) clearLines() int {
	dst := b.height() - 1
	for src := b.height() - 1; src >= 0; src-- {
		if b.isRowFull(src) {
			continue
		}
		copy(b.grid[dst], b.grid[src])
		dst--
	}
	cleared := dst + 1
	for y := 0; y <= dst; y++ {
		clear(b.grid[y])
	}
	return cleared
}

// Game is the full play state: board, falling piece, next piece, score.
type Game struct {
	board    Board
	piece    Piece
	next     Piece
	score    int
	lines    int
	gameOver bool
	rng      *rand.Rand

	fallTimer  time.Duration // time since last gravity step
	lockTimer  time.Duration // time spent resting on something
	lockResets int           // lock-timer restarts used by this piece

	clearing   []int         // full rows waiting to be removed (top to bottom)
	clearTimer time.Duration // time since those rows filled
}

func NewGame(w, h int, rng *rand.Rand) *Game {
	g := &Game{board: NewBoard(w, h), rng: rng}
	g.next = g.randomShape()
	g.spawn()
	return g
}

func (g *Game) randomShape() Piece {
	return shapes[g.rng.IntN(len(shapes))]
}

// spawn moves next into play at the top center; game over if it can't fit.
func (g *Game) spawn() {
	p := g.next
	minY := 0
	for _, c := range p.cells {
		minY = min(minY, c.y)
	}
	p.pos = Point{g.board.width()/2 - 1, -minY}
	g.piece = p
	g.next = g.randomShape()
	g.fallTimer, g.lockTimer, g.lockResets = 0, 0, 0
	if !g.board.canFit(p) {
		g.gameOver = true
	}
}

// try replaces the falling piece with p if it fits. A successful move
// while resting restarts the lock timer, up to maxLockResets times.
func (g *Game) try(p Piece) bool {
	if g.busy() || !g.board.canFit(p) {
		return false
	}
	g.piece = p
	if g.lockTimer > 0 && g.lockResets < maxLockResets {
		g.lockTimer = 0
		g.lockResets++
	}
	return true
}

func (g *Game) Left()  { g.try(g.piece.left()) }
func (g *Game) Right() { g.try(g.piece.right()) }

func (g *Game) Rotate() {
	r := g.piece.rotate()
	for _, dx := range kicks {
		if g.try(r.shift(dx, 0)) {
			return
		}
	}
}

// Down moves the piece one row (soft drop). Resting pieces are left to
// the lock delay in Update.
func (g *Game) Down() {
	if g.busy() || g.board.isTouchingBottom(g.piece) {
		return
	}
	g.piece = g.piece.down()
	g.fallTimer = 0
}

// busy reports whether the player can't act: game over or rows clearing.
func (g *Game) busy() bool { return g.gameOver || len(g.clearing) > 0 }

// Update advances time by dt: finishes a line clear after clearDelay,
// applies gravity, and locks the piece once it has rested for lockDelay.
func (g *Game) Update(dt time.Duration) {
	if g.gameOver {
		return
	}
	if len(g.clearing) > 0 {
		g.clearTimer += dt
		if g.clearTimer >= clearDelay {
			g.finishClear()
		}
		return
	}
	if g.board.isTouchingBottom(g.piece) {
		g.fallTimer = 0
		g.lockTimer += dt
		if g.lockTimer >= lockDelay {
			g.place()
		}
		return
	}
	g.lockTimer = 0
	g.fallTimer += dt
	if g.fallTimer >= g.GravityInterval() {
		g.piece = g.piece.down()
		g.fallTimer = 0
	}
}

// Drop moves the piece all the way down and locks it.
func (g *Game) Drop() {
	if g.busy() {
		return
	}
	for !g.board.isTouchingBottom(g.piece) {
		g.piece = g.piece.down()
	}
	g.place()
}

// place locks the piece. Full rows are held for clearDelay (so the UI
// can animate them) before finishClear removes them and spawns.
func (g *Game) place() {
	g.board.lock(g.piece)
	for y := range g.board.height() {
		if g.board.isRowFull(y) {
			g.clearing = append(g.clearing, y)
		}
	}
	if len(g.clearing) == 0 {
		g.spawn()
	}
	g.clearTimer = 0
}

func (g *Game) finishClear() {
	n := g.board.clearLines()
	g.lines += n
	g.score += lineScores[n]
	g.clearing = nil
	g.spawn()
}

// ClearProgress is how far the current line-clear is, 0..1.
func (g *Game) ClearProgress() float64 {
	return min(1, float64(g.clearTimer)/float64(clearDelay))
}

func (g *Game) Level() int { return g.lines / 10 }

// GravityInterval is how long between automatic Down calls.
func (g *Game) GravityInterval() time.Duration {
	ms := max(100, 1000-g.Level()*75)
	return time.Duration(ms) * time.Millisecond
}

// ghost is where the falling piece would land if dropped.
func (g *Game) ghost() Piece {
	p := g.piece
	for !g.board.isTouchingBottom(p) {
		p = p.down()
	}
	return p
}
