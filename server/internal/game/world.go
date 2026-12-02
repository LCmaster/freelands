package game

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

const (
	defaultTickRateHz  = 20
	commandBufferSize  = 256
	tickLagWarnPercent = 0.5
)

type World struct {
	tickRateHz     int
	tick           uint64
	defaultStageID StageID

	stages      map[StageID]*Stage
	players     map[PlayerID]*Player
	playerConns map[PlayerID]*Connection
	sessions    map[PlayerID]*PlayerSession
	connections map[ConnectionID]*Connection

	commands chan func()
}

func NewWorld(tickRateHz int) *World {
	if tickRateHz <= 0 {
		tickRateHz = defaultTickRateHz
	}
	return &World{
		tickRateHz:  tickRateHz,
		stages:      make(map[StageID]*Stage),
		players:     make(map[PlayerID]*Player),
		sessions:    make(map[PlayerID]*PlayerSession),
		connections: make(map[ConnectionID]*Connection),
		playerConns: make(map[PlayerID]*Connection),
		commands:    make(chan func(), commandBufferSize),
	}
}

func (w *World) AddStage(stage *Stage) {
	if stage == nil {
		return
	}
	w.stages[stage.ID] = stage
	if w.defaultStageID.IsNil() {
		w.defaultStageID = stage.ID
	}
}

func (w *World) SetDefaultStage(id StageID) {
	w.defaultStageID = id
}

func (w *World) TickRateHz() int {
	return w.tickRateHz
}

func (w *World) RegisterConnection(conn *Connection) {
	w.enqueue(func() {
		w.connections[conn.ID] = conn
	})
}

func (w *World) UnregisterConnection(connID ConnectionID) {
	w.enqueue(func() {
		w.handleDisconnect(connID)
	})
}

func (w *World) EnqueueMessage(connID ConnectionID, msg protocol.Message) {
	w.enqueue(func() {
		w.handleMessage(connID, msg)
	})
}

func (w *World) enqueue(fn func()) {
	select {
	case w.commands <- fn:
	default:
		slog.Warn("World command queue full, dropping command")
	}
}

func (w *World) Run(ctx context.Context) {
	tickDuration := time.Second / time.Duration(w.tickRateHz)
	dt := tickDuration.Seconds()
	lagThreshold := time.Duration(float64(tickDuration) * tickLagWarnPercent)

	ticker := time.NewTicker(tickDuration)
	defer ticker.Stop()

	slog.Info("World simulation started", slog.Int("tick_rate_hz", w.tickRateHz), slog.Int("stages", len(w.stages)))

	for {
		select {
		case <-ctx.Done():
			slog.Info("World simulation stopping")
			return
		case cmd := <-w.commands:
			cmd()
		case <-ticker.C:
			// Drain any queued commands before stepping simulation.
			w.drainCommands()

			start := time.Now()
			w.step(dt)
			if elapsed := time.Since(start); elapsed > lagThreshold {
				slog.Warn("World tick lag detected", slog.Duration("elapsed", elapsed), slog.Uint64("tick", w.tick))
			}
		}
	}
}

func (w *World) drainCommands() {
	for {
		select {
		case cmd := <-w.commands:
			cmd()
		default:
			return
		}
	}
}

func (w *World) step(dt float64) {
	w.tick++

	for _, stage := range w.stages {
		if !stage.IsActive() {
			continue
		}

		stage.Tick(dt)

		snapMsg, err := protocol.NewEvent(protocol.ActionStageSnapshot, buildStageSnapshot(stage, w.tick))
		if err != nil {
			slog.Error("Failed to encode stage snapshot", slog.String("stage", stage.Name), slog.Any("error", err))
			continue
		}
		w.broadcastStageSnapshot(stage, snapMsg)
	}
}

func (w *World) handleMessage(connID ConnectionID, msg protocol.Message) {
	conn, ok := w.connections[connID]
	if !ok {
		return
	}

	var err error
	switch msg.Action {
	case protocol.ActionHandshake:
		err = w.handleHandshake(conn, msg)
	case protocol.ActionStageLoaded:
		err = w.handleStageLoaded(conn, msg)
	case protocol.ActionMove:
		err = w.handleMove(conn, msg)
	case protocol.ActionChat:
		err = w.handleChat(conn, msg)
	default:
		err = &protocol.ProtocolError{Code: protocol.ErrUnknownAction, Message: "Unsupported action."}
	}

	if err != nil {
		var perr *protocol.ProtocolError
		if errors.As(err, &perr) {
			conn.Send(perr.ToMessage(msg.RequestID))
		} else {
			slog.Error("Unexpected error handling message", slog.String("action", msg.Action), slog.Any("error", err))
			conn.Send(protocol.NewError(msg.RequestID, protocol.ErrInvalidMessage, "Request could not be processed."))
		}
	}
}

func (w *World) handleHandshake(conn *Connection, msg protocol.Message) error {
	if !conn.PlayerID.IsNil() {
		return &protocol.ProtocolError{Code: protocol.ErrInvalidStageState, Message: "Handshake already completed."}
	}

	req, err := protocol.DecodePayload[protocol.HandshakeRequestPayload](msg)
	if err != nil {
		return err
	}

	stage, ok := w.stages[w.defaultStageID]
	if !ok {
		return fmt.Errorf("default stage %s not registered", w.defaultStageID)
	}

	playerID := NewPlayerID()
	name := req.PlayerName
	if name == "" {
		name = "Adventurer-" + playerID.String()[:6]
	}

	player := &Player{
		ID:   playerID,
		Name: name,
	}
	session := &PlayerSession{
		PlayerID:       playerID,
		ConnectionID:   conn.ID,
		PendingStageID: stage.ID,
		PendingSpawn:   DefaultSpawnPoint,
		State:          SessionStateStageLoading,
	}

	conn.PlayerID = playerID
	w.players[playerID] = player
	w.sessions[playerID] = session
	w.playerConns[playerID] = conn

	resp, err := protocol.NewResponse(protocol.ActionHandshake, msg.RequestID, protocol.HandshakeResponsePayload{
		Success:         true,
		PlayerID:        playerID.String(),
		PlayerName:      player.Name,
		ProtocolVersion: protocol.ProtocolVersion,
		TickRateHz:      w.tickRateHz,
	})
	if err != nil {
		return err
	}
	conn.Send(resp)

	loadEvt, err := protocol.NewEvent(protocol.ActionLoadStage, protocol.LoadStagePayload{
		StageID:   stage.ID.String(),
		StageName: stage.Name,
	})
	if err != nil {
		return err
	}
	conn.Send(loadEvt)

	slog.Info("Player handshake completed",
		slog.String("player_id", playerID.String()),
		slog.String("player_name", player.Name),
		slog.String("pending_stage", stage.Name),
	)
	return nil
}

func (w *World) handleStageLoaded(conn *Connection, msg protocol.Message) error {
	session, err := w.requireSession(conn)
	if err != nil {
		return err
	}

	req, err := protocol.DecodePayload[protocol.StageLoadedPayload](msg)
	if err != nil {
		return err
	}

	parsedID, parseErr := uuid.Parse(req.StageID)
	if parseErr != nil {
		return &protocol.ProtocolError{Code: protocol.ErrInvalidPayload, Message: "stage_id must be a valid UUID."}
	}
	targetStageID := StageID(parsedID)

	if session.State != SessionStateStageLoading || session.PendingStageID != targetStageID {
		return &protocol.ProtocolError{Code: protocol.ErrInvalidStageState, Message: "Stage is not pending load."}
	}

	stage, ok := w.stages[targetStageID]
	if !ok {
		return &protocol.ProtocolError{Code: protocol.ErrInvalidStageState, Message: "Target stage does not exist."}
	}

	player := w.players[session.PlayerID]
	avatar := stage.AddPlayer(player, session.PendingSpawn, nil)

	session.StageID = stage.ID
	session.PendingStageID = StageID{}
	session.PendingSpawn = ""
	session.State = SessionStateStageLoaded

	snapMsg, err := protocol.NewEvent(protocol.ActionStageSnapshot, buildStageSnapshot(stage, w.tick))
	if err != nil {
		return err
	}
	conn.Send(snapMsg)

	joinedMsg, err := protocol.NewEvent(protocol.ActionPlayerJoined, protocol.PlayerJoinedPayload{
		StageID:    stage.ID.String(),
		PlayerID:   player.ID.String(),
		PlayerName: player.Name,
		Entity:     buildEntitySnapshot(stage, avatar),
	})
	if err != nil {
		return err
	}
	w.broadcastStage(stage, joinedMsg, player.ID)

	slog.Info("Player spawned in stage",
		slog.String("player_id", player.ID.String()),
		slog.String("stage", stage.Name),
		slog.Int("stage_players", stage.PlayerCount()),
	)
	return nil
}

func (w *World) handleMove(conn *Connection, msg protocol.Message) error {
	session, stage, err := w.requireActiveStage(conn)
	if err != nil {
		return err
	}

	req, err := protocol.DecodePayload[protocol.MoveRequestPayload](msg)
	if err != nil {
		return err
	}

	player := w.players[session.PlayerID]
	entity, ok := stage.GetEntity(player.EntityID)
	if !ok || entity.Components.Movement == nil {
		return &protocol.ProtocolError{Code: protocol.ErrInvalidStageState, Message: "Player entity cannot move."}
	}

	dest := stage.ClampPosition(Vec3{X: *req.X, Y: entity.Transform.Position.Y, Z: *req.Z})
	entity.Components.Movement.Destination = dest
	entity.Components.Movement.Path = []Vec3{dest}
	entity.Components.Movement.NextWaypoint = 0
	return nil
}

func (w *World) handleChat(conn *Connection, msg protocol.Message) error {
	session, stage, err := w.requireActiveStage(conn)
	if err != nil {
		return err
	}

	req, err := protocol.DecodePayload[protocol.ChatSendPayload](msg)
	if err != nil {
		return err
	}

	player := w.players[session.PlayerID]
	chatEvt, err := protocol.NewEvent(protocol.ActionChat, protocol.ChatEventPayload{
		StageID:    stage.ID.String(),
		PlayerID:   player.ID.String(),
		PlayerName: player.Name,
		Text:       req.Text,
	})
	if err != nil {
		return err
	}

	w.broadcastStage(stage, chatEvt, PlayerID{})
	return nil
}

func (w *World) handleDisconnect(connID ConnectionID) {
	conn, ok := w.connections[connID]
	if !ok {
		return
	}
	delete(w.connections, connID)

	if conn.PlayerID.IsNil() {
		return
	}

	playerID := conn.PlayerID
	player := w.players[playerID]
	session := w.sessions[playerID]

	delete(w.playerConns, playerID)
	delete(w.sessions, playerID)
	delete(w.players, playerID)

	if session != nil && session.State == SessionStateStageLoaded {
		if stage, exists := w.stages[session.StageID]; exists {
			var entityIDStr string
			if player != nil && player.EntityID != uuid.Nil {
				entityIDStr = player.EntityID.String()
			}
			stage.RemovePlayer(playerID)

			leftMsg, err := protocol.NewEvent(protocol.ActionPlayerLeft, protocol.PlayerLeftPayload{
				StageID:  stage.ID.String(),
				PlayerID: playerID.String(),
				EntityID: entityIDStr,
			})
			if err == nil {
				w.broadcastStage(stage, leftMsg, playerID)
			}

			slog.Info("Player removed from stage on disconnect",
				slog.String("player_id", playerID.String()),
				slog.String("stage", stage.Name),
				slog.Int("stage_players", stage.PlayerCount()),
			)
		}
	}
}

func (w *World) requireSession(conn *Connection) (*PlayerSession, error) {
	if conn.PlayerID.IsNil() {
		return nil, &protocol.ProtocolError{Code: protocol.ErrHandshakeRequired, Message: "Handshake is required before sending gameplay messages."}
	}
	session, ok := w.sessions[conn.PlayerID]
	if !ok {
		return nil, &protocol.ProtocolError{Code: protocol.ErrHandshakeRequired, Message: "Active session not found."}
	}
	return session, nil
}

func (w *World) requireActiveStage(conn *Connection) (*PlayerSession, *Stage, error) {
	session, err := w.requireSession(conn)
	if err != nil {
		return nil, nil, err
	}
	if session.State != SessionStateStageLoaded {
		return nil, nil, &protocol.ProtocolError{Code: protocol.ErrInvalidStageState, Message: "Player has not finished loading into a stage."}
	}
	stage, ok := w.stages[session.StageID]
	if !ok {
		return nil, nil, &protocol.ProtocolError{Code: protocol.ErrInvalidStageState, Message: "Current stage not found."}
	}
	return session, stage, nil
}

func (w *World) broadcastStage(stage *Stage, msg protocol.Message, exclude PlayerID) {
	for pid := range stage.Players {
		if !exclude.IsNil() && pid == exclude {
			continue
		}
		if conn, ok := w.playerConns[pid]; ok {
			if !conn.Send(msg) {
				slog.Warn("Player reliable buffer full, dropping message",
					slog.String("player_id", pid.String()),
					slog.String("action", msg.Action),
				)
			}
		}
	}
}

func (w *World) broadcastStageSnapshot(stage *Stage, msg protocol.Message) {
	for pid := range stage.Players {
		if conn, ok := w.playerConns[pid]; ok {
			conn.SendSnapshot(msg)
		}
	}
}

func buildStageSnapshot(stage *Stage, tick uint64) protocol.StageSnapshotPayload {
	entities := make([]protocol.EntitySnapshot, 0, len(stage.Entities))
	for _, e := range stage.Entities {
		entities = append(entities, buildEntitySnapshot(stage, e))
	}
	return protocol.StageSnapshotPayload{
		StageID:  stage.ID.String(),
		Tick:     tick,
		Entities: entities,
	}
}

func buildEntitySnapshot(stage *Stage, e *Entity) protocol.EntitySnapshot {
	tr, ok := stage.WorldTransform(e.ID)
	if !ok {
		tr = e.Transform
	}
	return protocol.EntitySnapshot{
		ID:          e.ID.String(),
		Kind:        string(e.Kind),
		ArchetypeID: e.ArchetypeID,
		Position: protocol.Vec3Payload{
			X: tr.Position.X,
			Y: tr.Position.Y,
			Z: tr.Position.Z,
		},
		Rotation: protocol.QuatPayload{
			X: tr.Rotation.X,
			Y: tr.Rotation.Y,
			Z: tr.Rotation.Z,
			W: tr.Rotation.W,
		},
	}
}
