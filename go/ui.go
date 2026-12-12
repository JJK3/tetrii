package main

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"time"

	gc "github.com/rthornton128/goncurses"
)

const (
	boardW, boardH = 10, 20
	cellW          = 2  // screen cols per board cell
	sideGap        = 3  // cols between board and sidebar
	sideW          = 18 // sidebar width
	frameTime      = 16 // ms; input poll / redraw interval
	popupTime      = 1500 * time.Millisecond

	// screen size the layout needs
	needW = boardW*cellW + 2 + sideGap + sideW
	needH = boardH + 2
)

// Color pairs. Piece colors use their Color value (1-7) for solid blocks
// and ghostBase+Color for the landing preview.
const (
	ghostBase int16 = 10
	pairDot   int16 = 20 // empty-cell grid dots
	pairFrame int16 = 21 // borders
	pairLabel int16 = 22 // muted labels
	pairText  int16 = 23 // values and body text
	pairTitle int16 = 24 // highlighted text
	pairFlash int16 = 25 // line-clear flash (solid white)
	pairSpark int16 = 26 // line-clear sparkles
)

// tintedGhost is true when the terminal has enough colors to draw the
// ghost as a faint tint of the piece color; otherwise it's colored dots.
var tintedGhost bool

type state int

const (
	ready state = iota
	playing
	paused
	over
)

// ui holds everything the screen needs beyond the Game itself.
type ui struct {
	w      *gc.Window
	g      *Game
	state  state
	best   int
	popup  string
	popEnd time.Time
	seen   int // lines already announced
	oy, ox int // top-left of the board frame
}

// ---------------------------------------------------------------- colors

func initColors() error {
	if !gc.HasColors() {
		return nil
	}
	if err := gc.StartColor(); err != nil {
		return err
	}
	bg := int16(-1)
	if gc.UseDefaultColors() != nil {
		bg = gc.C_BLACK
	}
	rich := gc.Colors() >= 256
	orange, gray := int16(gc.C_WHITE), int16(gc.C_WHITE)
	if rich {
		orange, gray = 208, 240
	} else if gc.Colors() >= 16 {
		gray = 8
	}
	pieces := map[Color]int16{
		Cyan: gc.C_CYAN, Yellow: gc.C_YELLOW, Purple: gc.C_MAGENTA,
		Green: gc.C_GREEN, Red: gc.C_RED, Blue: gc.C_BLUE, Orange: orange,
	}
	// very dark shades of each piece color, for the ghost tint
	shades := map[Color]int16{
		Cyan: 23, Yellow: 58, Purple: 53, Green: 22, Red: 52, Blue: 17, Orange: 94,
	}
	tintedGhost = rich
	for c, col := range pieces {
		gc.InitPair(int16(c), gc.C_BLACK, col)
		if rich {
			gc.InitPair(ghostBase+int16(c), col, shades[c])
		} else {
			gc.InitPair(ghostBase+int16(c), col, bg)
		}
	}
	gc.InitPair(pairFlash, gc.C_BLACK, gc.C_WHITE)
	gc.InitPair(pairSpark, gc.C_YELLOW, bg)
	gc.InitPair(pairDot, gray, bg)
	gc.InitPair(pairFrame, gray, bg)
	gc.InitPair(pairLabel, gray, bg)
	gc.InitPair(pairText, gc.C_WHITE, bg)
	gc.InitPair(pairTitle, gc.C_CYAN, bg)
	return nil
}

// ---------------------------------------------------------------- drawing helpers

func (u *ui) print(y, x int, pair int16, attr gc.Char, s string) {
	u.w.AttrOn(gc.ColorPair(pair) | attr)
	u.w.MovePrint(y, x, s)
	u.w.AttrOff(gc.ColorPair(pair) | attr)
}

func (u *ui) char(y, x int, pair int16, attr gc.Char, ch gc.Char) {
	u.w.MoveAddChar(y, x, ch|gc.ColorPair(pair)|attr)
}

// box draws a frame with its top-left at (y, x) and outer size h×w,
// clearing the inside.
func (u *ui) box(y, x, h, w int) {
	p := pairFrame
	u.char(y, x, p, 0, gc.ACS_ULCORNER)
	u.char(y, x+w-1, p, 0, gc.ACS_URCORNER)
	u.char(y+h-1, x, p, 0, gc.ACS_LLCORNER)
	u.char(y+h-1, x+w-1, p, 0, gc.ACS_LRCORNER)
	for i := x + 1; i < x+w-1; i++ {
		u.char(y, i, p, 0, gc.ACS_HLINE)
		u.char(y+h-1, i, p, 0, gc.ACS_HLINE)
	}
	for j := y + 1; j < y+h-1; j++ {
		u.char(j, x, p, 0, gc.ACS_VLINE)
		u.char(j, x+w-1, p, 0, gc.ACS_VLINE)
		for i := x + 1; i < x+w-1; i++ {
			u.char(j, i, pairText, 0, ' ')
		}
	}
}

// cellYX is the screen position of board cell (x, y).
func (u *ui) cellYX(p Point) (int, int) {
	return u.oy + 1 + p.y, u.ox + 1 + p.x*cellW
}

func (u *ui) block(y, x int, c Color) {
	u.print(y, x, int16(c), 0, "  ")
}

// ghost draws a faint landing marker: a dark tint of the piece color,
// or on low-color terminals a dim colored dot like the empty grid.
func (u *ui) ghost(y, x int, c Color) {
	if tintedGhost {
		u.print(y, x, ghostBase+int16(c), 0, "  ")
		return
	}
	u.char(y, x, ghostBase+int16(c), gc.A_DIM, gc.ACS_BULLET)
}

// drawClearing animates rows being cleared: a quick white flash, then
// the row bursts outward from the middle with sparkles at the edge.
func (u *ui) drawClearing() {
	const flashEnd = 0.35
	t := u.g.ClearProgress()
	w := u.g.board.width()
	for _, y := range u.g.clearing {
		for x := range w {
			sy, sx := u.cellYX(Point{x, y})
			if t < flashEnd {
				if int(t/0.07)%2 == 0 {
					u.print(sy, sx, pairFlash, 0, "  ")
				} // odd frames: leave the row's own colors showing
				continue
			}
			// distance from the center, in cells: 0 for the middle pair
			d := float64(x) - float64(w-1)/2
			if d < 0 {
				d = -d
			}
			edge := (t - flashEnd) / (1 - flashEnd) * (float64(w)/2 + 1)
			switch {
			case d < edge-1.5: // already gone
				u.char(sy, sx, pairDot, gc.A_DIM, gc.ACS_BULLET)
				u.char(sy, sx+1, pairDot, 0, ' ')
			case d < edge: // the burst front
				spark := gc.Char('*')
				if (x+int(t*20))%2 == 0 {
					spark = '+'
				}
				u.char(sy, sx, pairSpark, gc.A_BOLD, spark)
				u.char(sy, sx+1, pairSpark, 0, ' ')
			default: // not reached yet
				u.print(sy, sx, pairFlash, 0, "  ")
			}
		}
	}
}

// ---------------------------------------------------------------- screen parts

func (u *ui) drawBoard() {
	b := u.g.board
	u.box(u.oy, u.ox, b.height()+2, b.width()*cellW+2)
	for y, row := range b.grid {
		for x, c := range row {
			sy, sx := u.cellYX(Point{x, y})
			if c == Empty {
				u.char(sy, sx, pairDot, gc.A_DIM, gc.ACS_BULLET)
			} else {
				u.block(sy, sx, c)
			}
		}
	}
	if u.state != playing && u.state != paused {
		return
	}
	g := u.g
	if len(g.clearing) > 0 {
		u.drawClearing()
		return
	}
	for _, p := range g.ghost().boardCells() {
		sy, sx := u.cellYX(p)
		u.ghost(sy, sx, g.piece.color)
	}
	for _, p := range g.piece.boardCells() {
		sy, sx := u.cellYX(p)
		u.block(sy, sx, g.piece.color)
	}
}

// drawPreview draws p centered in a box of outer size h×w at (y, x).
func (u *ui) drawPreview(y, x, h, w int, p Piece) {
	u.box(y, x, h, w)
	minX, maxX, minY, maxY := 9, -9, 9, -9
	for _, c := range p.cells {
		minX, maxX = min(minX, c.x), max(maxX, c.x)
		minY, maxY = min(minY, c.y), max(maxY, c.y)
	}
	pw, ph := (maxX-minX+1)*cellW, maxY-minY+1
	top, left := y+(h-ph)/2, x+(w-pw)/2
	for _, c := range p.cells {
		u.block(top+c.y-minY, left+(c.x-minX)*cellW, p.color)
	}
}

func (u *ui) drawSidebar() {
	g := u.g
	x := u.ox + g.board.width()*cellW + 2 + sideGap
	y := u.oy

	u.print(y, x, pairLabel, 0, "NEXT")
	u.drawPreview(y+1, x, 4, 12, g.next)

	u.print(y+6, x, pairLabel, 0, "SCORE")
	u.print(y+7, x, pairText, gc.A_BOLD, commas(g.score))

	u.print(y+9, x, pairLabel, 0, "LINES")
	u.print(y+9, x+9, pairLabel, 0, "LEVEL")
	u.print(y+10, x, pairText, gc.A_BOLD, strconv.Itoa(g.lines))
	u.print(y+10, x+9, pairText, gc.A_BOLD, strconv.Itoa(g.Level()+1))

	if u.popup != "" && time.Now().Before(u.popEnd) {
		u.print(y+12, x, pairTitle, gc.A_BOLD, u.popup)
	}

	u.print(y+15, x, pairLabel, 0, "CONTROLS")
	keys := []struct {
		keys []gc.Char
		text string
	}{
		{[]gc.Char{gc.ACS_LARROW, ' ', gc.ACS_RARROW}, "move"},
		{[]gc.Char{gc.ACS_UARROW}, "rotate"},
		{[]gc.Char{gc.ACS_DARROW}, "soft drop"},
		{[]gc.Char{'S', 'P', 'A', 'C', 'E'}, "hard drop"},
		{[]gc.Char{'P'}, "pause"},
		{[]gc.Char{'Q'}, "quit"},
	}
	for i, k := range keys {
		for j, ch := range k.keys {
			u.char(y+16+i, x+j, pairTitle, gc.A_BOLD, ch)
		}
		u.print(y+16+i, x+7, pairText, 0, k.text)
	}
}

type line struct {
	text string
	pair int16
	attr gc.Char
}

// drawOverlay draws a centered message box over the board.
func (u *ui) drawOverlay(lines []line) {
	b := u.g.board
	w := b.width()*cellW - 2
	h := len(lines) + 4
	y := u.oy + 1 + (b.height()-h)/2
	x := u.ox + 2
	u.box(y, x, h, w)
	for i, l := range lines {
		u.print(y+2+i, x+(w-len(l.text))/2, l.pair, l.attr, l.text)
	}
}

func (u *ui) overlayLines() []line {
	title := func(s string) line { return line{s, pairTitle, gc.A_BOLD} }
	text := func(s string) line { return line{s, pairText, 0} }
	muted := func(s string) line { return line{s, pairLabel, 0} }
	blank := line{}
	switch u.state {
	case ready:
		return []line{title("READY"), blank, muted("Press any key")}
	case paused:
		return []line{title("PAUSED"), blank, muted("P to resume")}
	case over:
		return []line{
			title("GAME OVER"), blank,
			text("Score " + commas(u.g.score)),
			muted("Best  " + commas(u.best)), blank,
			title("R  play again"),
			muted("Q  quit"),
		}
	}
	return nil
}

func (u *ui) tooSmall() bool {
	rows, cols := u.w.MaxYX()
	return rows < needH || cols < needW
}

func (u *ui) draw() {
	u.w.Erase()
	rows, cols := u.w.MaxYX()
	if u.tooSmall() {
		msg := fmt.Sprintf("Make the terminal at least %dx%d", needW, needH)
		u.print(rows/2, max(0, (cols-len(msg))/2), pairText, gc.A_BOLD, msg)
		u.w.Refresh()
		return
	}
	u.oy, u.ox = (rows-needH)/2, (cols-needW)/2
	u.drawBoard()
	u.drawSidebar()
	if lines := u.overlayLines(); lines != nil {
		u.drawOverlay(lines)
	}
	u.w.Refresh()
}

// ---------------------------------------------------------------- game flow

func commas(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func newGame() *Game {
	seed := uint64(time.Now().UnixNano())
	return NewGame(boardW, boardH, rand.New(rand.NewPCG(seed, seed>>1)))
}

func (u *ui) flash(msg string) {
	u.popup, u.popEnd = msg, time.Now().Add(popupTime)
}

// handle applies one key press. Returns false to quit.
func (u *ui) handle(k gc.Key) bool {
	if k == 'q' || k == 'Q' {
		return false
	}
	switch u.state {
	case ready:
		if k != 0 && k != gc.KEY_RESIZE {
			u.state = playing
		}
	case paused:
		if k == 'p' || k == 'P' {
			u.state = playing
		}
	case over:
		if k == 'r' || k == 'R' {
			u.g, u.state, u.popup, u.seen = newGame(), playing, "", 0
		}
	case playing:
		g := u.g
		switch k {
		case gc.KEY_LEFT:
			g.Left()
		case gc.KEY_RIGHT:
			g.Right()
		case gc.KEY_UP:
			g.Rotate()
		case gc.KEY_DOWN:
			g.Down()
		case ' ':
			g.Drop()
		case 'p', 'P':
			u.state = paused
		}
	}
	return true
}

// tick advances the game by dt and reacts to line clears and game over.
func (u *ui) tick(dt time.Duration) {
	if u.state != playing {
		return
	}
	g := u.g
	g.Update(dt)
	if n := g.lines - u.seen; n > 0 {
		msg := fmt.Sprintf("+%d  %d LINE", lineScores[n], n)
		if n > 1 {
			msg += "S"
		}
		if g.Level() > u.seen/10 {
			msg = fmt.Sprintf("LEVEL %d!", g.Level()+1)
		}
		u.seen = g.lines
		u.flash(msg)
	}
	if g.gameOver {
		u.state = over
		u.best = max(u.best, g.score)
	}
}

// runUI runs the game in the terminal until the player quits.
// Single goroutine: input is polled with a short timeout so curses is
// never touched concurrently; elapsed time is fed to Game.Update.
func runUI() error {
	w, err := gc.Init()
	if err != nil {
		return err
	}
	u := &ui{w: w, g: newGame()}
	defer func() { fmt.Printf("Score: %s  Lines: %d\n", commas(u.g.score), u.g.lines) }() // runs after gc.End
	defer gc.End()

	gc.Echo(false)
	gc.CBreak(true)
	_ = gc.Cursor(0)
	_ = w.Keypad(true)
	w.Timeout(frameTime)
	if err := initColors(); err != nil {
		return err
	}

	last := time.Now()
	for {
		u.draw()
		k := w.GetChar()
		if !u.handle(k) {
			return nil
		}
		if u.state == playing && u.tooSmall() {
			u.state = paused
		}
		now := time.Now()
		u.tick(now.Sub(last))
		last = now
	}
}
