package wsapi

import "expvar"

// metricSet is the process's answer to "how is the game actually being played",
// which a dozen scattered slog calls cannot answer. It is exposed at GET
// /debug/vars, but only when the operator opts in by setting OANQUAN_DEBUG_ADDR
// to a separate listen address: see cmd/oanquan-server/main.go. Nothing here is
// read anywhere in the game logic.
//
// expvar's registry is a process-wide singleton by design, so these are
// package-level rather than server-instance fields: a second *Server in the same
// process, as in every wsapi test, shares one set of counters rather than
// fighting to register a second one under the same name.
type metricSet struct {
	connectionsOpen  *expvar.Int
	connectionsTotal *expvar.Int

	// roomsLive and roomsTotal are keyed "bot", "local" or "pvp".
	roomsLive  *expvar.Map
	roomsTotal *expvar.Map

	// gamesStarted and gamesFinished are keyed the same way.
	gamesStarted  *expvar.Map
	gamesFinished *expvar.Map

	movesSubmitted *expvar.Int
	movesAccepted  *expvar.Int
	// movesRejected is keyed by the wire RejectReason name.
	movesRejected *expvar.Map

	chatLines *expvar.Int

	// joinsRefused is keyed by the same UI error code the client is sent, so a
	// reader checking this counter against the frontend copy is checking against
	// the same string.
	joinsRefused *expvar.Map

	// botMoves is keyed by bot.Difficulty.String().
	botMoves *expvar.Map

	resumesAttempted *expvar.Int
	resumesSucceeded *expvar.Int

	// quickMatchQueued, quickMatchCancelled and quickMatchMatched count the three
	// things that can happen to a QuickMatch: it waits, it is withdrawn (by
	// CancelQuickMatch, a disconnect, or entering a room another way), or it is
	// paired. Matched counts pairings, not players, so it rises by one per room a
	// quick match opened.
	quickMatchQueued    *expvar.Int
	quickMatchCancelled *expvar.Int
	quickMatchMatched   *expvar.Int
}

// metrics is the one instance every call site writes through. Built at package
// init rather than lazily, so every counter exists, reading zero, from the
// moment the process starts, whether or not OANQUAN_DEBUG_ADDR is ever set.
var metrics = newMetricSet()

func newMetricSet() *metricSet {
	return &metricSet{
		connectionsOpen:  expvar.NewInt("oanquan_connections_open"),
		connectionsTotal: expvar.NewInt("oanquan_connections_total"),
		roomsLive:        expvar.NewMap("oanquan_rooms_live"),
		roomsTotal:       expvar.NewMap("oanquan_rooms_total"),
		gamesStarted:     expvar.NewMap("oanquan_games_started"),
		gamesFinished:    expvar.NewMap("oanquan_games_finished"),
		movesSubmitted:   expvar.NewInt("oanquan_moves_submitted"),
		movesAccepted:    expvar.NewInt("oanquan_moves_accepted"),
		movesRejected:    expvar.NewMap("oanquan_moves_rejected"),
		chatLines:        expvar.NewInt("oanquan_chat_lines"),
		joinsRefused:     expvar.NewMap("oanquan_joins_refused"),
		botMoves:         expvar.NewMap("oanquan_bot_moves"),
		resumesAttempted: expvar.NewInt("oanquan_resumes_attempted"),
		resumesSucceeded: expvar.NewInt("oanquan_resumes_succeeded"),

		quickMatchQueued:    expvar.NewInt("oanquan_quick_match_queued"),
		quickMatchCancelled: expvar.NewInt("oanquan_quick_match_cancelled"),
		quickMatchMatched:   expvar.NewInt("oanquan_quick_match_matched"),
	}
}
