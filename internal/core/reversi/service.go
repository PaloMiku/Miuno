/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package reversi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The errors a caller reacts to.
var (
	// ErrNoSuchGame is returned when the game is not there.
	ErrNoSuchGame = errors.New("reversi: the game is not there")
	// ErrNoSuchUser is returned when the opponent is not there.
	ErrNoSuchUser = errors.New("reversi: the opponent is not there")
	// ErrYourself is returned when the caller wants to play itself.
	ErrYourself = errors.New("reversi: the opponent is the caller")
	// ErrGameEnded is returned when the game is over.
	ErrGameEnded = errors.New("reversi: the game is over")
	// ErrAccessDenied is returned when the caller does not play the game.
	ErrAccessDenied = errors.New("reversi: the game belongs to other accounts")
)

// The times of a match, the way the upstream backend keeps them.
const (
	// invitationTimeout is the time an invitation waits for an answer.
	invitationTimeout = 20 * time.Second
	// matchingTimeout is the time a request to play anybody waits.
	matchingTimeout = 15 * time.Second
	// existingGameWindow is the time an unstarted game is found and reused
	// rather than a new one made.
	existingGameWindow = 3 * time.Minute
)

// The map every game starts from.
var defaultMap = []string{
	"--------",
	"--------",
	"--------",
	"---wb---",
	"---bw---",
	"--------",
	"--------",
	"--------",
}

// Service keeps the games of reversi and the invitations between the
// accounts that want to play.
//
// The upstream backend keeps the pending invitations and the state of a game
// in Redis; the port keeps the invitations in the process, where it keeps the
// stream, and the state of a game in the table, so that the answer of an
// endpoint and the answer of a client of the stream see the same game.
type Service struct {
	queries *sqlc.Queries
	users   *user.Service

	// mu makes the changes of the games one at a time.
	//
	// A game is read, changed and written back, and two moves that read the
	// same board would lose one of them. The upstream backend has one thread
	// to run them; the port has the lock.
	mu sync.Mutex

	// invitations holds the accounts that asked to play another account, by
	// the account that was asked.
	invitations map[string]map[string]time.Time
	// waiting holds the accounts that asked to play anybody.
	waiting []waitingAccount

	// now answers the moment of a request, so that a test may move it.
	now func() time.Time
	// readyDelay is the time the start of a game waits after both players
	// are ready.
	readyDelay time.Duration
	// randomInt answers a number below the given one, so that a test may fix
	// the choices of the match and of the color.
	randomInt func(n int) int
}

// waitingAccount is an account that asked to play anybody.
type waitingAccount struct {
	// userID is the account.
	userID string
	// noIrregularRules says that the account asked for a game of the usual
	// rules alone.
	noIrregularRules bool
	// at is the moment the account asked.
	at time.Time
}

// NewService returns a Service that works on the given queries.
func NewService(queries *sqlc.Queries, users *user.Service) *Service {
	return &Service{
		queries:     queries,
		users:       users,
		invitations: make(map[string]map[string]time.Time),
		now:         time.Now,
		readyDelay:  3 * time.Second,
		randomInt:   rand.Intn,
	}
}

// ListOptions describes a page of games.
type ListOptions struct {
	// Limit is the number of games the page holds.
	Limit int
	// SinceID and UntilID are the ends of the page.
	SinceID *string
	// UntilID is the end of the page.
	UntilID *string
	// SinceDate and UntilDate are the moments of the ends.
	SinceDate *time.Time
	// UntilDate is the moment of the other end.
	UntilDate *time.Time
	// Mine keeps the games of one account, started or not.
	Mine bool
	// UserID is the account whose games a page of Mine holds.
	UserID string
}

// MatchSpecificUser matches the caller with the given account.
//
// The rules are the ones of the upstream ReversiService.matchSpecificUser: a
// game the two accounts made in the last three minutes is reused, an
// invitation the target made in the last twenty seconds is answered at once,
// and otherwise the caller invites the target and waits.
func (s *Service) MatchSpecificUser(ctx context.Context, me, target *sqlc.User, multiple bool) (*sqlc.ReversiGame, error) {
	if target.ID == me.ID {
		return nil, ErrYourself
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()

	if !multiple {
		game, err := s.unstartedBetween(ctx, me.ID, target.ID, now)
		if err != nil {
			return nil, err
		}
		if game != nil {
			return game, nil
		}
	}

	if s.takeInvitation(me.ID, target.ID, now) {
		return s.matched(ctx, target.ID, me.ID, false, now)
	}

	s.addInvitation(target.ID, me.ID, now)
	packed, err := s.users.Pack(ctx, me, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     target,
	})
	if err != nil {
		return nil, err
	}
	publishReversi(target.ID, stream.EventReversiInvited, map[string]any{"user": packed})
	return nil, nil
}

// MatchAnyUser matches the caller with anybody who wants to play.
//
// The rules are the ones of the upstream ReversiService.matchAnyUser: a game
// the caller made in the last three minutes is reused, an invitation the
// caller received is answered first, then the newest account that waits is
// matched, and otherwise the caller waits too.
func (s *Service) MatchAnyUser(ctx context.Context, me *sqlc.User, noIrregularRules, multiple bool) (*sqlc.ReversiGame, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()

	if !multiple {
		game, err := s.unstartedOfMine(ctx, me.ID, now)
		if err != nil {
			return nil, err
		}
		if game != nil {
			return game, nil
		}
	}

	if inviterID, ok := s.pickInvitation(me.ID, now); ok {
		return s.matched(ctx, inviterID, me.ID, false, now)
	}

	if matchedID, irregularAllowed, ok := s.pickWaiting(me.ID, now); ok {
		return s.matched(ctx, matchedID, me.ID, noIrregularRules || irregularAllowed, now)
	}

	s.addWaiting(me.ID, noIrregularRules, now)
	return nil, nil
}

// CancelMatchSpecific withdraws the invitation of the caller to the given
// account.
func (s *Service) CancelMatchSpecific(meID, targetID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.removeInvitation(targetID, meID)
}

// CancelMatchAny withdraws the request of the caller to play anybody.
func (s *Service) CancelMatchAny(meID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.removeWaiting(meID)
}

// Invitations answers the accounts that asked the caller to play.
func (s *Service) Invitations(meID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.invitationsOf(meID, s.now())
}

// Games answers a page of games.
func (s *Service) Games(ctx context.Context, opts ListOptions) ([]sqlc.ReversiGame, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	var userID *string
	if opts.UserID != "" {
		userID = &opts.UserID
	}

	games, err := s.queries.ReversiGames(ctx, sqlc.ReversiGamesParams{
		Mine:      opts.Mine,
		UserID:    userID,
		SinceID:   since,
		UntilID:   until,
		Ascending: ascending,
		Limit:     int32(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("reversi: read the games: %w", err)
	}
	return games, nil
}

// Get answers the game with the given identifier, or nil when there is none.
func (s *Service) Get(ctx context.Context, gameID string) (*sqlc.ReversiGame, error) {
	game, err := s.queries.ReversiGameOfID(ctx, gameID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reversi: read the game: %w", err)
	}
	return &game, nil
}

// GameReady writes the readiness of a player and starts the game when both
// are ready.
func (s *Service) GameReady(ctx context.Context, gameID, userID string, ready bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	game, err := s.Get(ctx, gameID)
	if err != nil || game == nil {
		return err
	}
	if game.IsStarted {
		return nil
	}
	if game.User1ID != userID && game.User2ID != userID {
		return nil
	}

	if err := s.queries.ReversiGameSetReady(ctx, sqlc.ReversiGameSetReadyParams{
		UserID: userID,
		Ready:  ready,
		ID:     gameID,
	}); err != nil {
		return fmt.Errorf("reversi: write the readiness: %w", err)
	}

	user1Ready := game.User1Ready
	user2Ready := game.User2Ready
	if game.User1ID == userID {
		user1Ready = ready
	} else {
		user2Ready = ready
	}

	publishGame(gameID, stream.EventReversiChangeReadyStates, map[string]any{
		"user1": user1Ready,
		"user2": user2Ready,
	})

	if ready && user1Ready && user2Ready {
		time.AfterFunc(s.readyDelay, func() { s.startWhenReady(gameID) })
	}
	return nil
}

// UpdateSettings writes a rule of a game that has not started.
func (s *Service) UpdateSettings(ctx context.Context, gameID, userID, key string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	game, err := s.Get(ctx, gameID)
	if err != nil || game == nil {
		return err
	}
	if game.IsStarted {
		return nil
	}
	if game.User1ID != userID && game.User2ID != userID {
		return nil
	}
	if game.User1ID == userID && game.User1Ready {
		return nil
	}
	if game.User2ID == userID && game.User2Ready {
		return nil
	}

	if err := s.writeSetting(ctx, gameID, key, value); err != nil {
		return err
	}

	publishGame(gameID, stream.EventReversiUpdateSettings, map[string]any{
		"userId": userID,
		"key":    key,
		"value":  value,
	})
	return nil
}

// IsValidUpdateKey tells whether a rule of a game may be changed.
func IsValidUpdateKey(key string) bool {
	switch key {
	case "map", "bw", "isLlotheo", "canPutEverywhere", "loopedBoard", "timeLimitForEachTurn":
		return true
	}
	return false
}

// IsValidUpdateValue tells whether a value is one the rule may take.
func IsValidUpdateValue(key string, value any) bool {
	switch key {
	case "map":
		_, ok := stringRows(value)
		return ok
	case "bw":
		bw, ok := value.(string)
		return ok && (bw == "random" || bw == "1" || bw == "2")
	case "isLlotheo", "canPutEverywhere", "loopedBoard":
		_, ok := value.(bool)
		return ok
	case "timeLimitForEachTurn":
		number, ok := numberValue(value)
		return ok && number >= 0
	}
	return false
}

// PutStone puts a stone of a player.
//
// A move that the rules refuse is dropped in silence, the way the upstream
// service drops it.
func (s *Service) PutStone(ctx context.Context, gameID, userID string, pos int, logID *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	game, err := s.Get(ctx, gameID)
	if err != nil || game == nil {
		return err
	}
	if !game.IsStarted || game.IsEnded {
		return nil
	}
	if game.User1ID != userID && game.User2ID != userID {
		return nil
	}

	myColor := ColorWhite
	if (game.User1ID == userID && game.Black != nil && *game.Black == 1) ||
		(game.User2ID == userID && game.Black != nil && *game.Black == 2) {
		myColor = ColorBlack
	}

	rows, err := DecodeLogs(game.Logs)
	if err != nil {
		return err
	}
	logs := DeserializeLogs(rows)
	engine := Restore(game.Map, optionsOf(game), logs)
	if engine.Turn() != myColor || !engine.CanPut(myColor, pos) {
		return nil
	}

	engine.PutStone(pos)

	now := s.now()
	logs = append(logs, Log{Time: now.UnixMilli(), Player: myColor, Pos: pos})
	encoded, err := EncodeLogs(logs)
	if err != nil {
		return err
	}

	crc := fmt.Sprintf("%d", engine.CRC32())
	if err := s.queries.ReversiGameSetLogs(ctx, sqlc.ReversiGameSetLogsParams{
		Logs:  encoded,
		CRC32: crc,
		ID:    gameID,
	}); err != nil {
		return fmt.Errorf("reversi: write the move: %w", err)
	}

	publishGame(gameID, stream.EventReversiLog, map[string]any{
		"time":      now.UnixMilli(),
		"player":    myColor == ColorBlack,
		"operation": "put",
		"pos":       pos,
		"id":        logID,
	})

	if !engine.IsEnded() {
		return nil
	}

	game.Logs = encoded
	game.CRC32 = &crc
	return s.endGame(ctx, game, winnerOf(engine, game), "play", now)
}

// Surrender ends a game with the other player as the winner.
func (s *Service) Surrender(ctx context.Context, gameID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	game, err := s.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if game == nil {
		return ErrNoSuchGame
	}
	if game.IsEnded {
		return ErrGameEnded
	}
	if game.User1ID != userID && game.User2ID != userID {
		return ErrAccessDenied
	}

	winnerID := game.User2ID
	if game.User2ID == userID {
		winnerID = game.User1ID
	}
	return s.endGame(ctx, game, &winnerID, "surrender", s.now())
}

// CheckTimeout ends a game whose turn took too long.
func (s *Service) CheckTimeout(ctx context.Context, gameID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	game, err := s.Get(ctx, gameID)
	if err != nil || game == nil {
		return err
	}
	if !game.IsStarted || game.IsEnded {
		return nil
	}

	rows, err := DecodeLogs(game.Logs)
	if err != nil {
		return err
	}
	logs := DeserializeLogs(rows)
	engine := Restore(game.Map, optionsOf(game), logs)
	if engine.Turn() == ColorNone {
		return nil
	}

	started := game.StartedAt.Time
	if len(logs) > 0 {
		started = time.UnixMilli(logs[len(logs)-1].Time)
	}
	deadline := started.Add(time.Duration(game.TimeLimitForEachTurn) * time.Second)
	if s.now().Before(deadline) {
		return nil
	}

	winnerID := game.User1ID
	if engine.Turn() == ColorBlack {
		if game.Black != nil && *game.Black == 1 {
			winnerID = game.User2ID
		}
	} else if game.Black != nil && *game.Black == 2 {
		winnerID = game.User2ID
	}
	return s.endGame(ctx, game, &winnerID, "timeout", s.now())
}

// CancelGame takes an unstarted game away.
func (s *Service) CancelGame(ctx context.Context, gameID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	game, err := s.Get(ctx, gameID)
	if err != nil || game == nil {
		return err
	}
	if game.IsStarted {
		return nil
	}
	if game.User1ID != userID && game.User2ID != userID {
		return nil
	}

	if err := s.queries.ReversiGameDelete(ctx, gameID); err != nil {
		return fmt.Errorf("reversi: delete the game: %w", err)
	}
	publishGame(gameID, stream.EventReversiCanceled, map[string]any{"userId": userID})
	return nil
}

// CheckCRC answers the game when the checksum the client has differs from
// the checksum of the instance.
func (s *Service) CheckCRC(ctx context.Context, gameID, crc string) (*sqlc.ReversiGame, error) {
	game, err := s.Get(ctx, gameID)
	if err != nil {
		return nil, err
	}
	if game == nil {
		return nil, ErrNoSuchGame
	}
	if game.CRC32 != nil && *game.CRC32 == crc {
		return nil, nil
	}
	return game, nil
}

// PackDetailed renders a game with every property the API answers.
func (s *Service) PackDetailed(ctx context.Context, game *sqlc.ReversiGame) (map[string]any, error) {
	packed, err := s.pack(ctx, []sqlc.ReversiGame{*game}, true)
	if err != nil {
		return nil, err
	}
	return packed[0].(map[string]any), nil
}

// PackLite renders a game without the board and the logs.
func (s *Service) PackLiteMany(ctx context.Context, games []sqlc.ReversiGame) ([]any, error) {
	return s.pack(ctx, games, false)
}

// pack renders a list of games, with the players packed once.
func (s *Service) pack(ctx context.Context, games []sqlc.ReversiGame, detailed bool) ([]any, error) {
	ids := make([]string, 0, len(games)*2)
	seen := make(map[string]bool, len(games)*2)
	for i := range games {
		for _, id := range []string{games[i].User1ID, games[i].User2ID} {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}

	packedUsers := make(map[string]any, len(ids))
	if len(ids) > 0 {
		accounts, err := s.users.FindByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, account := range accounts {
			packed, err := s.users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite})
			if err != nil {
				return nil, err
			}
			packedUsers[account.ID] = packed
		}
	}

	out := make([]any, 0, len(games))
	for i := range games {
		game := &games[i]
		created, err := mid.ParseAID(game.ID)
		if err != nil {
			return nil, fmt.Errorf("reversi: read the creation time: %w", err)
		}

		user1 := packedUsers[game.User1ID]
		user2 := packedUsers[game.User2ID]

		entry := map[string]any{
			"id":                   game.ID,
			"createdAt":            isoString(created),
			"startedAt":            optionalTime(game.StartedAt),
			"endedAt":              optionalTime(game.EndedAt),
			"isStarted":            game.IsStarted,
			"isEnded":              game.IsEnded,
			"user1Id":              game.User1ID,
			"user2Id":              game.User2ID,
			"user1":                user1,
			"user2":                user2,
			"winnerId":             game.WinnerID,
			"winner":               winnerOfGame(game, user1, user2),
			"surrenderedUserId":    game.SurrenderedUserID,
			"timeoutUserId":        game.TimeoutUserID,
			"black":                game.Black,
			"bw":                   bwOf(game.BW),
			"isLlotheo":            game.IsLlotheo,
			"canPutEverywhere":     game.CanPutEverywhere,
			"loopedBoard":          game.LoopedBoard,
			"timeLimitForEachTurn": int(game.TimeLimitForEachTurn),
			"noIrregularRules":     game.NoIrregularRules,
		}

		if detailed {
			entry["form1"] = decodeJSON(game.Form1)
			entry["form2"] = decodeJSON(game.Form2)
			entry["user1Ready"] = game.User1Ready
			entry["user2Ready"] = game.User2Ready

			rows, err := DecodeLogs(game.Logs)
			if err != nil {
				return nil, err
			}
			logs := make([]any, 0, len(rows))
			for _, row := range rows {
				logs = append(logs, row)
			}
			entry["logs"] = logs
			entry["map"] = game.Map
		}

		out = append(out, entry)
	}
	return out, nil
}

// startWhenReady starts a game whose two players are ready.
func (s *Service) startWhenReady(gameID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// The game is started by the client that watches it, and a failure here
	// is a game that stays unstarted rather than a request that fails.
	_ = s.startGame(context.Background(), gameID)
}

// startGame writes the first turn of a game whose players are ready.
func (s *Service) startGame(ctx context.Context, gameID string) error {
	game, err := s.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if game == nil {
		return ErrNoSuchGame
	}
	if game.IsStarted || game.IsEnded || !game.User1Ready || !game.User2Ready {
		return nil
	}

	now := s.now()
	black := int32(1)
	switch game.BW {
	case "random":
		if s.randomInt(2) > 0 {
			black = 2
		}
	case "2":
		black = 2
	}

	engine := NewGame(game.Map, optionsOf(game))
	crc := fmt.Sprintf("%d", engine.CRC32())

	if err := s.queries.ReversiGameStart(ctx, sqlc.ReversiGameStartParams{
		Moment: pgtype.Timestamptz{Time: now, Valid: true},
		Black:  black,
		CRC32:  crc,
		ID:     gameID,
	}); err != nil {
		return fmt.Errorf("reversi: start the game: %w", err)
	}

	game.IsStarted = true
	game.StartedAt = pgtype.Timestamptz{Time: now, Valid: true}
	game.Black = &black
	game.CRC32 = &crc

	if engine.IsEnded() {
		winnerID := winnerAtStart(engine, game)
		return s.endGame(ctx, game, winnerID, "play", now)
	}

	packed, err := s.PackDetailed(ctx, game)
	if err != nil {
		return err
	}
	publishGame(gameID, stream.EventReversiStarted, map[string]any{"game": packed})
	return nil
}

// endGame writes the end of a game and tells the players.
func (s *Service) endGame(ctx context.Context, game *sqlc.ReversiGame, winnerID *string, reason string, now time.Time) error {
	var surrendered, timeout *string
	if winnerID != nil {
		surrendered = nil
		timeout = nil
		if winnerID != nil && game.User1ID == *winnerID {
			if reason == "surrender" {
				surrendered = &game.User2ID
			}
			if reason == "timeout" {
				timeout = &game.User2ID
			}
		} else {
			if reason == "surrender" {
				surrendered = &game.User1ID
			}
			if reason == "timeout" {
				timeout = &game.User1ID
			}
		}
	}
	if reason == "play" {
		surrendered = nil
		timeout = nil
	}

	if err := s.queries.ReversiGameEnd(ctx, sqlc.ReversiGameEndParams{
		Moment:            pgtype.Timestamptz{Time: now, Valid: true},
		WinnerID:          winnerID,
		SurrenderedUserID: surrendered,
		TimeoutUserID:     timeout,
		ID:                game.ID,
	}); err != nil {
		return fmt.Errorf("reversi: end the game: %w", err)
	}

	game.IsEnded = true
	game.EndedAt = pgtype.Timestamptz{Time: now, Valid: true}
	game.WinnerID = winnerID
	game.SurrenderedUserID = surrendered
	game.TimeoutUserID = timeout

	packed, err := s.PackDetailed(ctx, game)
	if err != nil {
		return err
	}
	publishGame(game.ID, stream.EventReversiEnded, map[string]any{
		"winnerId": winnerID,
		"game":     packed,
	})
	return nil
}

// matched writes a game of two accounts and tells the one that waited.
func (s *Service) matched(ctx context.Context, parentID, childID string, noIrregularRules bool, now time.Time) (*sqlc.ReversiGame, error) {
	id := mid.AID(now)
	if err := s.queries.ReversiGameCreate(ctx, sqlc.ReversiGameCreateParams{
		ID:               id,
		User1ID:          parentID,
		User2ID:          childID,
		Map:              append([]string(nil), defaultMap...),
		NoIrregularRules: noIrregularRules,
	}); err != nil {
		return nil, fmt.Errorf("reversi: write the game: %w", err)
	}

	game := &sqlc.ReversiGame{
		ID:                   id,
		User1ID:              parentID,
		User2ID:              childID,
		Map:                  append([]string(nil), defaultMap...),
		BW:                   "random",
		TimeLimitForEachTurn: 90,
		NoIrregularRules:     noIrregularRules,
		Logs:                 []byte("[]"),
	}

	packed, err := s.PackDetailed(ctx, game)
	if err != nil {
		return nil, err
	}
	publishReversi(parentID, stream.EventReversiMatched, map[string]any{"game": packed})
	return game, nil
}

// unstartedBetween answers the unstarted game of two accounts of the window.
func (s *Service) unstartedBetween(ctx context.Context, user1ID, user2ID string, now time.Time) (*sqlc.ReversiGame, error) {
	game, err := s.queries.ReversiGameBetweenUnstarted(ctx, sqlc.ReversiGameBetweenUnstartedParams{
		SinceID: mid.AID(now.Add(-existingGameWindow)),
		User1ID: user1ID,
		User2ID: user2ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reversi: read the game of two accounts: %w", err)
	}
	return &game, nil
}

// unstartedOfMine answers the newest unstarted game of an account.
func (s *Service) unstartedOfMine(ctx context.Context, userID string, now time.Time) (*sqlc.ReversiGame, error) {
	game, err := s.queries.ReversiGameOfMineUnstarted(ctx, sqlc.ReversiGameOfMineUnstartedParams{
		SinceID: mid.AID(now.Add(-existingGameWindow)),
		UserID:  userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reversi: read the game of an account: %w", err)
	}
	return &game, nil
}

// writeSetting writes one of the rules a game may be changed with.
func (s *Service) writeSetting(ctx context.Context, gameID, key string, value any) error {
	switch key {
	case "map":
		rows, ok := stringRows(value)
		if !ok {
			return nil
		}
		return s.queries.ReversiGameSetMap(ctx, sqlc.ReversiGameSetMapParams{Map: rows, ID: gameID})
	case "bw":
		bw, ok := value.(string)
		if !ok || (bw != "random" && bw != "1" && bw != "2") {
			return nil
		}
		return s.queries.ReversiGameSetBW(ctx, sqlc.ReversiGameSetBWParams{BW: bw, ID: gameID})
	case "isLlotheo":
		if v, ok := value.(bool); ok {
			return s.queries.ReversiGameSetIsLlotheo(ctx, sqlc.ReversiGameSetIsLlotheoParams{Value: v, ID: gameID})
		}
	case "canPutEverywhere":
		if v, ok := value.(bool); ok {
			return s.queries.ReversiGameSetCanPutEverywhere(ctx, sqlc.ReversiGameSetCanPutEverywhereParams{Value: v, ID: gameID})
		}
	case "loopedBoard":
		if v, ok := value.(bool); ok {
			return s.queries.ReversiGameSetLoopedBoard(ctx, sqlc.ReversiGameSetLoopedBoardParams{Value: v, ID: gameID})
		}
	case "timeLimitForEachTurn":
		if v, ok := numberValue(value); ok && v >= 0 {
			return s.queries.ReversiGameSetTimeLimit(ctx, sqlc.ReversiGameSetTimeLimitParams{Value: int16(v), ID: gameID})
		}
	}
	return nil
}

// The invitations of an account.

// addInvitation records that an account asked to play another one.
func (s *Service) addInvitation(targetID, inviterID string, now time.Time) {
	list := s.invitations[targetID]
	if list == nil {
		list = make(map[string]time.Time)
		s.invitations[targetID] = list
	}
	list[inviterID] = now
}

// removeInvitation drops an invitation that was answered or withdrawn.
func (s *Service) removeInvitation(targetID, inviterID string) {
	list := s.invitations[targetID]
	delete(list, inviterID)
	if len(list) == 0 {
		delete(s.invitations, targetID)
	}
}

// takeInvitation answers whether an account invited another one inside the
// window, and drops the invitation.
func (s *Service) takeInvitation(targetID, inviterID string, now time.Time) bool {
	list := s.invitations[targetID]
	at, ok := list[inviterID]
	if !ok || now.Sub(at) > invitationTimeout || at.After(now) {
		return false
	}
	s.removeInvitation(targetID, inviterID)
	return true
}

// invitationsOf answers the accounts that invited one inside the window.
func (s *Service) invitationsOf(targetID string, now time.Time) []string {
	list := s.invitations[targetID]
	out := make([]string, 0, len(list))
	for inviterID, at := range list {
		if at.After(now) || now.Sub(at) > invitationTimeout {
			continue
		}
		out = append(out, inviterID)
	}
	sort.Slice(out, func(i, j int) bool {
		return list[out[i]].Before(list[out[j]])
	})
	return out
}

// pickInvitation chooses one of the invitations of an account, at random the
// way the upstream backend chooses one, and drops it.
func (s *Service) pickInvitation(targetID string, now time.Time) (string, bool) {
	list := s.invitationsOf(targetID, now)
	if len(list) == 0 {
		return "", false
	}
	inviterID := list[s.randomInt(len(list))]
	s.removeInvitation(targetID, inviterID)
	return inviterID, true
}

// addWaiting records that an account waits for anybody.
func (s *Service) addWaiting(userID string, noIrregularRules bool, now time.Time) {
	for i := range s.waiting {
		if s.waiting[i].userID == userID {
			s.waiting[i] = waitingAccount{userID: userID, noIrregularRules: noIrregularRules, at: now}
			return
		}
	}
	s.waiting = append(s.waiting, waitingAccount{userID: userID, noIrregularRules: noIrregularRules, at: now})
}

// removeWaiting drops the request of an account.
func (s *Service) removeWaiting(userID string) {
	for i := range s.waiting {
		if s.waiting[i].userID == userID {
			s.waiting = append(s.waiting[:i], s.waiting[i+1:]...)
			return
		}
	}
}

// pickWaiting chooses the newest account that waits, other than the caller,
// and drops the requests the match answers.
func (s *Service) pickWaiting(meID string, now time.Time) (string, bool, bool) {
	fresh := s.waiting[:0]
	for _, entry := range s.waiting {
		if entry.at.After(now) || now.Sub(entry.at) > matchingTimeout {
			continue
		}
		fresh = append(fresh, entry)
	}
	s.waiting = fresh

	for i := len(s.waiting) - 1; i >= 0; i-- {
		entry := s.waiting[i]
		if entry.userID == meID {
			continue
		}
		s.removeWaiting(entry.userID)
		s.removeWaiting(meID)
		return entry.userID, entry.noIrregularRules, true
	}
	return "", false, false
}

// stringRows reads the map of a game out of a value of JSON.
func stringRows(value any) ([]string, bool) {
	switch rows := value.(type) {
	case []string:
		return rows, true
	case []any:
		out := make([]string, 0, len(rows))
		for _, row := range rows {
			text, ok := row.(string)
			if !ok {
				return nil, false
			}
			out = append(out, text)
		}
		return out, true
	}
	return nil, false
}

// optionsOf answers the rules of a game.
func optionsOf(game *sqlc.ReversiGame) Options {
	return Options{
		IsLlotheo:        game.IsLlotheo,
		CanPutEverywhere: game.CanPutEverywhere,
		LoopedBoard:      game.LoopedBoard,
	}
}

// winnerOf answers the winner of a game that ended with a move.
func winnerOf(engine *Game, game *sqlc.ReversiGame) *string {
	color := engine.Winner()
	if color == ColorNone {
		return nil
	}
	user1IsBlack := game.Black != nil && *game.Black == 1
	if (color == ColorBlack) == user1IsBlack {
		return &game.User1ID
	}
	return &game.User2ID
}

// winnerAtStart answers the winner of a board that ended before a move.
func winnerAtStart(engine *Game, game *sqlc.ReversiGame) *string {
	color := engine.Winner()
	if color == ColorNone {
		return nil
	}
	user1IsBlack := game.Black != nil && *game.Black == 1
	if (color == ColorBlack) == user1IsBlack {
		return &game.User1ID
	}
	return &game.User2ID
}

// winnerOfGame answers the account of the winner of a packed game.
func winnerOfGame(game *sqlc.ReversiGame, user1, user2 any) any {
	if game.WinnerID == nil {
		return nil
	}
	if *game.WinnerID == game.User1ID {
		return user1
	}
	return user2
}

// bwOf answers the color rule of a game, with the fallback of the upstream
// entity service.
func bwOf(bw string) string {
	if bw == "1" || bw == "2" {
		return bw
	}
	return "random"
}

// numberValue reads a number of the settings.
func numberValue(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	}
	return 0, false
}

// decodeJSON reads a nullable JSONB column.
func decodeJSON(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	return value
}

// optionalTime renders a time that may be missing.
func optionalTime(value pgtype.Timestamptz) any {
	if !value.Valid {
		return nil
	}
	return isoString(value.Time)
}

// isoString renders a time the way the JavaScript toISOString does.
func isoString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// publishReversi tells the connections of an account of an event.
func publishReversi(userID, eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: string(stream.DeliveryReversi),
		Body: stream.ReversiStreamEvent{UserID: userID, Type: eventType, Body: body},
	})
}

// publishGame tells the connections that watch a game of an event.
func publishGame(gameID, eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: string(stream.DeliveryReversiGame),
		Body: stream.ReversiGameStreamEvent{GameID: gameID, Type: eventType, Body: body},
	})
}
