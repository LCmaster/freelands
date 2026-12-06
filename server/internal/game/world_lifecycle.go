package game

import (
	"fmt"
	"log/slog"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	"github.com/google/uuid"
)

func (w *World) registerWorldCommands() {
	command.Handle(w.commands, w.handleHandshake)
	command.Handle(w.commands, w.handleStageLoaded)
	command.Handle(w.commands, w.handleChat)
}

func (w *World) handleHandshake(cmd HandshakeCommand) error {
	client, ok := w.clients[cmd.ClientID]
	if !ok {
		return ErrClientDisconnected
	}
	if client.Player != nil {
		return &protocol.ProtocolError{Code: protocol.ErrAlreadyHandshaked, Message: "Handshake already completed."}
	}

	stage, ok := w.stages[w.defaultStageID]
	if !ok {
		return fmt.Errorf("default stage %s not registered", w.defaultStageID)
	}

	playerID := NewPlayerID()
	name := cmd.PlayerName
	if name == "" {
		name = "Adventurer-" + playerID.String()[:6]
	}

	client.Player = &Player{
		ID:   playerID,
		Name: name,
	}
	client.PendingStageID = stage.ID
	client.PendingSpawn = DefaultSpawnPoint
	client.State = ClientStateStageLoading
	w.playerClients[playerID] = client

	slog.Info("Player handshake completed",
		slog.String("player_id", playerID.String()),
		slog.String("player_name", name),
		slog.String("pending_stage", stage.Name),
	)
	return nil
}

func (w *World) sendHandshakeSuccess(client *Client, requestID string) {
	if client.Player == nil {
		return
	}
	stage, ok := w.stages[client.PendingStageID]
	if !ok {
		w.sendCommandError(client, protocol.ActionHandshake, requestID, fmt.Errorf("pending stage %s not found", client.PendingStageID))
		return
	}

	resp, err := protocol.NewResponse(protocol.ActionHandshake, requestID, protocol.HandshakeResponsePayload{
		Success:         true,
		PlayerID:        client.Player.ID.String(),
		PlayerName:      client.Player.Name,
		ProtocolVersion: protocol.ProtocolVersion,
		TickRateHz:      w.tickRateHz,
	})
	if err != nil {
		w.sendCommandError(client, protocol.ActionHandshake, requestID, err)
		return
	}
	client.Send(resp)

	loadEvt, err := protocol.NewEvent(protocol.ActionStageLoad, protocol.LoadStagePayload{
		StageID:   stage.ID.String(),
		StageName: stage.Name,
	})
	if err != nil {
		slog.Error("Failed to encode stage.load event", slog.Any("error", err))
		return
	}
	client.Send(loadEvt)
}

func (w *World) handleStageLoaded(cmd StageLoadedCommand) error {
	client, ok := w.clients[cmd.ClientID]
	if !ok {
		return ErrClientDisconnected
	}
	targetStageID := cmd.StageID

	if client.State != ClientStateStageLoading || client.PendingStageID != targetStageID {
		return &protocol.ProtocolError{Code: protocol.ErrInvalidStageState, Message: "Stage is not pending load."}
	}

	stage, ok := w.stages[targetStageID]
	if !ok {
		return &protocol.ProtocolError{Code: protocol.ErrStageNotFound, Message: "Target stage does not exist."}
	}

	player := client.Player
	avatarID := stage.AddPlayer(player, client.PendingSpawn)

	client.StageID = stage.ID
	client.PendingStageID = StageID{}
	client.PendingSpawn = ""
	client.State = ClientStateStageLoaded

	snapMsg, err := protocol.NewEvent(protocol.ActionSnapshot, buildStageSnapshot(stage, w.tick))
	if err != nil {
		return err
	}
	client.Send(snapMsg)

	joinedMsg, err := protocol.NewEvent(protocol.ActionPlayerJoined, protocol.PlayerJoinedPayload{
		StageID:    stage.ID.String(),
		PlayerID:   player.ID.String(),
		PlayerName: player.Name,
		Entity:     buildEntitySnapshot(stage, avatarID),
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

func (w *World) beginStageTransition(client *Client, fromStage, toStage *Stage, spawn SpawnPointID) error {
	player := client.Player
	var entityIDStr string
	if player.EntityID != uuid.Nil {
		entityIDStr = player.EntityID.String()
	}

	fromStage.RemovePlayer(player.ID)

	leftMsg, err := protocol.NewEvent(protocol.ActionPlayerLeft, protocol.PlayerLeftPayload{
		StageID:  fromStage.ID.String(),
		PlayerID: player.ID.String(),
		EntityID: entityIDStr,
	})
	if err != nil {
		return err
	}
	w.broadcastStage(fromStage, leftMsg, player.ID)

	if spawn == "" {
		spawn = DefaultSpawnPoint
	}
	client.StageID = StageID{}
	client.PendingStageID = toStage.ID
	client.PendingSpawn = spawn
	client.State = ClientStateStageLoading

	loadEvt, err := protocol.NewEvent(protocol.ActionStageLoad, protocol.LoadStagePayload{
		StageID:   toStage.ID.String(),
		StageName: toStage.Name,
	})
	if err != nil {
		return err
	}
	client.Send(loadEvt)

	slog.Info("Player transitioning stage",
		slog.String("player_id", player.ID.String()),
		slog.String("from_stage", fromStage.Name),
		slog.String("to_stage", toStage.Name),
	)
	return nil
}

func (w *World) handleChat(cmd ChatCommand) error {
	if cmd.Stage == nil || cmd.Player == nil {
		return ErrClientDisconnected
	}
	if _, ok := w.playerClients[cmd.Player.ID]; !ok {
		return ErrClientDisconnected
	}

	chatEvt, err := protocol.NewEvent(protocol.ActionChatMessage, protocol.ChatEventPayload{
		StageID:    cmd.Stage.ID.String(),
		PlayerID:   cmd.Player.ID.String(),
		PlayerName: cmd.Player.Name,
		Text:       cmd.Text,
	})
	if err != nil {
		return err
	}

	w.broadcastStage(cmd.Stage, chatEvt, PlayerID{})
	return nil
}

func (w *World) handleDisconnect(clientID ClientID) {
	client, ok := w.clients[clientID]
	if !ok {
		return
	}
	delete(w.clients, clientID)

	if client.Player == nil {
		return
	}

	player := client.Player
	delete(w.playerClients, player.ID)

	if client.State == ClientStateStageLoaded {
		if stage, exists := w.stages[client.StageID]; exists {
			var entityIDStr string
			if player.EntityID != uuid.Nil {
				entityIDStr = player.EntityID.String()
			}
			stage.RemovePlayer(player.ID)

			leftMsg, err := protocol.NewEvent(protocol.ActionPlayerLeft, protocol.PlayerLeftPayload{
				StageID:  stage.ID.String(),
				PlayerID: player.ID.String(),
				EntityID: entityIDStr,
			})
			if err == nil {
				w.broadcastStage(stage, leftMsg, player.ID)
			}

			slog.Info("Player removed from stage on disconnect",
				slog.String("player_id", player.ID.String()),
				slog.String("stage", stage.Name),
				slog.Int("stage_players", stage.PlayerCount()),
			)
		}
	}
}
