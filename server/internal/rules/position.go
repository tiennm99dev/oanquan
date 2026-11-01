// Package rules is the only implementation of the ô ăn quan rules. It is
// deterministic and performs no I/O: it reads no clock, draws no random numbers
// and imports only the standard library, so search can copy a Position freely.
package rules

// Every rule constant lives in this block.
const (
	squareCount = 12
	rowSize     = 5 // dân squares per player, and the stones one spread places

	startStones = 5  // small stones on each dân square at setup
	quanPoints  = 10 // points one quan stone is worth
	totalPoints = 70 // every point in the game: 10*5 small stones and 2 quan stones

	// A quan square holding fewer small stones than this cannot be captured,
	// whether or not it still has its quan stone.
	quanCaptureMin = 5

	repetitionLimit = 3   // the occurrence of a position that ends the game
	noProgressLimit = 60  // consecutive turns with no capture and no spread
	turnLimit       = 500 // total turns in one game

	// A turn makes at most rowSize*(D+1) lifts, where D is the dân stones when
	// it starts: every lift is ahead of the last stone, a relay crosses a quan
	// square within rowSize lifts or stops, and each crossing leaves one stone
	// in a quan square for good. D never exceeds totalPoints.
	maxLifts = rowSize * (totalPoints + 1)
)

// Seat identifies a player. It indexes the two-element arrays in Position and
// Result.
type Seat uint8

// The two seats. SeatA owns squares 1 to 5 and SeatB owns squares 7 to 11.
const (
	SeatA Seat = iota
	SeatB
)

func (s Seat) opponent() Seat { return s ^ 1 }

// Dir is the sowing direction, fixed for a whole turn.
type Dir int8

// DirCCW walks the ring upward through the square numbers and DirCW downward.
const (
	DirCCW Dir = 1
	DirCW  Dir = -1
)

// from returns the square one step away from sq in this direction.
func (d Dir) from(sq uint8) uint8 {
	return uint8((int(sq) + int(d) + squareCount) % squareCount)
}

// Move picks a square in the mover's row and a direction.
type Move struct {
	Square uint8
	Dir    Dir
}

// Position is the whole game state as a comparable value with no pointers.
//
// Squares 0 and 6 are quan squares, 1 to 5 are SeatA's row and 7 to 11 are
// SeatB's row. HasQuan[0] is the quan stone on square 0 and HasQuan[1] the one
// on square 6. Captured counts points, so a captured quan stone adds 10 and can
// later be spent as 10 small stones.
//
// During play sum(Small) + 10*count(HasQuan) + sum(Captured) is always 70.
type Position struct {
	Small    [squareCount]uint8
	HasQuan  [2]bool
	Captured [2]int16
	Debt     [2]int32 // unbounded in principle; a repeating line can keep adding to it
	ToMove   Seat
}

// Start returns the setup position with first to move.
func Start(first Seat) Position {
	p := Position{HasQuan: [2]bool{true, true}, ToMove: first}
	for sq := range p.Small {
		if !isQuanSquare(uint8(sq)) {
			p.Small[sq] = startStones
		}
	}
	return p
}

// LegalMoves writes every legal move into buf and returns them. A mover whose
// row is empty has none until BeginTurn has spread.
func (p *Position) LegalMoves(buf *[10]Move) []Move {
	moves := buf[:0]
	first := rowStart(p.ToMove)
	for sq := first; sq < first+rowSize; sq++ {
		if p.Small[sq] > 0 {
			moves = append(moves, Move{sq, DirCCW}, Move{sq, DirCW})
		}
	}
	return moves
}

// BothQuanCaptured reports whether both quan stones have left the board, which
// ends the game.
func (p *Position) BothQuanCaptured() bool {
	return !p.HasQuan[0] && !p.HasQuan[1]
}

func (p *Position) isLegal(m Move) bool {
	if m.Dir != DirCCW && m.Dir != DirCW {
		return false
	}
	first := rowStart(p.ToMove)
	return m.Square >= first && m.Square < first+rowSize && p.Small[m.Square] > 0
}

// isEmpty reports whether sq holds no small stones and no quan stone. Only this
// predicate decides whether a next square acts as a gap before a capture.
func (p *Position) isEmpty(sq uint8) bool {
	return p.Small[sq] == 0 && (!isQuanSquare(sq) || !p.HasQuan[quanIndex(sq)])
}

func (p *Position) rowEmpty(s Seat) bool {
	first := rowStart(s)
	for sq := first; sq < first+rowSize; sq++ {
		if p.Small[sq] > 0 {
			return false
		}
	}
	return true
}

func isQuanSquare(sq uint8) bool { return sq%(rowSize+1) == 0 }

func quanIndex(sq uint8) uint8 { return sq / (rowSize + 1) }

func rowStart(s Seat) uint8 { return uint8(s)*(rowSize+1) + 1 }
