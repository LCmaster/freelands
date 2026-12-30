package network

import (
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
	"github.com/google/uuid"
)

func (a *gameAdapter) subscribeStage() []func() {
	return []func(){
		events.On(a.bus, func(evt gameevents.StageLoadAssigned) {
			payload := protocol.LoadStagePayload{
				StageID:      evt.StageID.String(),
				StageName:    evt.StageName,
				StageSlug:    evt.StageSlug,
				VisualAsset:  evt.VisualAsset,
				Presentation: encodeStagePresentation(evt.Presentation),
			}
			if evt.Bounds != nil {
				payload.Bounds = &protocol.StageBoundsPayload{
					MinX: evt.Bounds.MinX,
					MaxX: evt.Bounds.MaxX,
					MinZ: evt.Bounds.MinZ,
					MaxZ: evt.Bounds.MaxZ,
				}
			}
			a.sendEvent(evt.SessionID, protocol.ActionStageLoad, payload, true)
		}),
		events.On(a.bus, func(evt gameevents.StageSnapshotUpdated) {
			payload := protocol.StageSnapshotPayload{
				StageID:  evt.StageID.String(),
				Tick:     evt.Tick,
				Entities: a.encodeEntityViews(evt.Entities),
			}
			if evt.LocalEntityID != uuid.Nil {
				payload.LocalEntityID = evt.LocalEntityID.String()
			}
			a.broadcastEvent(evt.Recipients, protocol.ActionSnapshot, payload, evt.Initial)
		}),
		events.On(a.bus, func(evt gameevents.PlayerResourcesUpdated) {
			payload := protocol.PlayerResourcesPayload{
				StageID:  evt.StageID.String(),
				EntityID: evt.EntityID.String(),
			}
			if evt.Stamina != nil {
				payload.Stamina = &protocol.ResourceSnapshot{
					Current: evt.Stamina.Current,
					Maximum: evt.Stamina.Maximum,
				}
			}
			if evt.Focus != nil {
				payload.Focus = &protocol.ResourceSnapshot{
					Current: evt.Focus.Current,
					Maximum: evt.Focus.Maximum,
				}
			}
			a.sendEvent(evt.SessionID, protocol.ActionPlayerResources, payload, evt.Reliable)
		}),
		events.On(a.bus, func(evt gameevents.PlayerJoinedStage) {
			a.broadcastEvent(evt.Recipients, protocol.ActionPlayerJoined, protocol.PlayerJoinedPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				PlayerName:  evt.PlayerName,
				Entity:      a.encodeEntityView(evt.Entity),
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.PlayerLeftStage) {
			var entityIDStr string
			if evt.EntityID != uuid.Nil {
				entityIDStr = evt.EntityID.String()
			}
			a.broadcastEvent(evt.Recipients, protocol.ActionPlayerLeft, protocol.PlayerLeftPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				EntityID:    entityIDStr,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.ChatMessageBroadcast) {
			a.broadcastEvent(evt.Recipients, protocol.ActionChatMessage, protocol.ChatEventPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				PlayerName:  evt.PlayerName,
				Text:        evt.Text,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.MoveResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionPlayerMove, protocol.MoveResponsePayload{
				Success: evt.Success,
			})
		}),
		events.On(a.bus, func(evt gameevents.InteractionResolved) {
			action, ok := mapInteractionAction(evt.Action)
			if !ok {
				a.logger.Error("Unsupported interaction action in InteractionResolved",
					logger.Int("action_code", int(evt.Action)),
					logger.String("session_id", evt.SessionID.String()),
					logger.String("correlation_id", evt.CorrelationID),
				)
				if evt.CorrelationID != "" {
					a.hub.Send(evt.SessionID, protocol.NewError(evt.CorrelationID, protocol.ErrInternal, "Interaction response could not be encoded."))
				}
				return
			}
			a.sendResponse(evt.SessionID, evt.CorrelationID, action, protocol.InteractResponsePayload{
				TargetID: evt.TargetID.String(),
				Success:  evt.Success,
				Message:  evt.Message,
			})
		}),
		events.On(a.bus, func(evt gameevents.ActionRejected) {
			a.hub.Send(evt.SessionID, protocol.NewError(evt.CorrelationID, mapRejectionCode(evt.Code), evt.Message))
		}),
		events.On(a.bus, func(evt gameevents.SessionRejected) {
			a.hub.RejectSession(
				evt.SessionID,
				ws.StatusInternalError,
				evt.Message,
				protocol.NewError("", mapRejectionCode(evt.Code), evt.Message),
			)
		}),
		events.On(a.bus, func(evt gameevents.PlayerRespawned) {
			a.broadcastEvent(evt.Recipients, protocol.ActionPlayerRespawned, protocol.PlayerRespawnedPayload{
				StageID:     evt.StageID.String(),
				CharacterID: evt.CharacterID.String(),
				EntityID:    evt.EntityID.String(),
				Position: protocol.Vec3Payload{
					X: evt.Position.X,
					Y: evt.Position.Y,
					Z: evt.Position.Z,
				},
				Rotation: protocol.QuatPayload{
					X: evt.Rotation.X,
					Y: evt.Rotation.Y,
					Z: evt.Rotation.Z,
					W: evt.Rotation.W,
				},
			}, true)
		}),
	}
}

func (a *gameAdapter) handleStageInbound(sessionID netevents.SessionID, msg protocol.Message) bool {
	switch msg.Action {
	case protocol.ActionStageLoaded:
		req, err := protocol.DecodePayload[protocol.StageLoadedPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		stageID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.StageID, "stage_id")
		if !ok {
			return true
		}
		a.bus.Publish(gameevents.StageLoadedRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			StageID:       stageID,
		})

	case protocol.ActionPlayerMove:
		req, err := protocol.DecodePayload[protocol.MoveRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		a.bus.Publish(gameevents.MoveRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			X:             *req.X,
			Z:             *req.Z,
			Y:             req.Y,
		})

	case protocol.ActionChatMessage:
		req, err := protocol.DecodePayload[protocol.ChatSendPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		a.bus.Publish(gameevents.ChatRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			Text:          req.Text,
		})

	case protocol.ActionDoorOpen, protocol.ActionDoorClose, protocol.ActionNPCTalk, protocol.ActionTargetAttack, protocol.ActionItemPickup, protocol.ActionContainerOpen, protocol.ActionMerchantOpen, protocol.ActionContemplationOpen:
		req, err := protocol.DecodePayload[protocol.InteractRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		targetID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.TargetID, "target_id")
		if !ok {
			return true
		}
		switch msg.Action {
		case protocol.ActionDoorOpen:
			a.bus.Publish(gameevents.DoorOpenRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionDoorClose:
			a.bus.Publish(gameevents.DoorCloseRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionNPCTalk:
			a.bus.Publish(gameevents.NPCTalkRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionTargetAttack:
			a.bus.Publish(gameevents.TargetAttackRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionItemPickup:
			a.bus.Publish(gameevents.ItemPickupRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionContainerOpen:
			a.bus.Publish(gameevents.ContainerOpenRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionMerchantOpen:
			a.bus.Publish(gameevents.MerchantOpenRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		case protocol.ActionContemplationOpen:
			a.bus.Publish(gameevents.ContemplationOpenRequested{SessionID: sessionID, CorrelationID: msg.RequestID, TargetID: targetID})
		}
	default:
		return false
	}
	return true
}

func (a *gameAdapter) encodeEntityViews(views []gameevents.EntityView) []protocol.EntitySnapshot {
	out := make([]protocol.EntitySnapshot, len(views))
	for i, v := range views {
		out[i] = a.encodeEntityView(v)
	}
	return out
}

func (a *gameAdapter) encodeEntityView(v gameevents.EntityView) protocol.EntitySnapshot {
	snap := protocol.EntitySnapshot{
		ID:          v.ID.String(),
		Kind:        v.Kind,
		ArchetypeID: v.ArchetypeID,
		ItemID:      v.ItemID,
		Quantity:    v.Quantity,
		Name:        v.Name,
		Position: protocol.Vec3Payload{
			X: v.Position.X,
			Y: v.Position.Y,
			Z: v.Position.Z,
		},
		Rotation: protocol.QuatPayload{
			X: v.Rotation.X,
			Y: v.Rotation.Y,
			Z: v.Rotation.Z,
			W: v.Rotation.W,
		},
	}
	if v.Interactable != nil {
		if action, ok := mapInteractionAction(v.Interactable.Action); ok {
			snap.Interactable = &protocol.InteractableSnapshot{
				Action: action,
				Label:  v.Interactable.Label,
				Range:  v.Interactable.Range,
			}
		} else {
			a.logger.Error("Unsupported interaction action in InteractableView",
				logger.Int("action_code", int(v.Interactable.Action)),
				logger.String("entity_id", v.ID.String()),
			)
		}
	}
	if v.Door != nil {
		snap.Door = &protocol.DoorSnapshot{
			IsOpen: v.Door.IsOpen,
		}
	}
	if v.Health != nil {
		snap.Health = &protocol.HealthSnapshot{
			Current: v.Health.Current,
			Maximum: v.Health.Maximum,
		}
	}
	if v.Appearance != nil {
		snap.Appearance = &protocol.CharacterAppearanceSnapshot{
			Body:        v.Appearance.Body,
			SkinColor:   v.Appearance.SkinColor,
			Hair:        v.Appearance.Hair,
			HairColor:   v.Appearance.HairColor,
			Beard:       v.Appearance.Beard,
			Outfit:      v.Appearance.Outfit,
			OutfitColor: v.Appearance.OutfitColor,
			AccentColor: v.Appearance.AccentColor,
			Pauldron:    v.Appearance.Pauldron,
			Hood:        v.Appearance.Hood,
		}
	}
	return snap
}

func encodeStagePresentation(v *gameevents.StagePresentationView) *protocol.StagePresentationPayload {
	if v == nil {
		return nil
	}
	out := &protocol.StagePresentationPayload{
		BackgroundColor:    v.BackgroundColor,
		HideAuthoredShells: v.HideAuthoredShells,
	}
	if v.Camera != nil {
		out.Camera = &protocol.StageCameraPayload{
			Offset:       v.Camera.Offset,
			ViewSpan:     v.Camera.ViewSpan,
			Near:         v.Camera.Near,
			Far:          v.Camera.Far,
			MinZoom:      v.Camera.MinZoom,
			MaxZoom:      v.Camera.MaxZoom,
			ShadowExtent: v.Camera.ShadowExtent,
		}
	}
	if v.Lighting != nil {
		l := &protocol.StageLightingPayload{
			HemisphereSky:        v.Lighting.HemisphereSky,
			HemisphereGround:     v.Lighting.HemisphereGround,
			HemisphereIntensity:  v.Lighting.HemisphereIntensity,
			DirectionalColor:     v.Lighting.DirectionalColor,
			DirectionalIntensity: v.Lighting.DirectionalIntensity,
			DirectionalOffset:    v.Lighting.DirectionalOffset,
		}
		if len(v.Lighting.PointLights) > 0 {
			l.PointLights = make([]protocol.StagePointLightPayload, len(v.Lighting.PointLights))
			for i, pl := range v.Lighting.PointLights {
				l.PointLights[i] = protocol.StagePointLightPayload{
					Position:  pl.Position,
					Color:     pl.Color,
					Intensity: pl.Intensity,
					Distance:  pl.Distance,
					Decay:     pl.Decay,
				}
			}
		}
		out.Lighting = l
	}
	if v.Atmosphere != nil {
		a := &protocol.StageAtmospherePayload{
			ToneMappingExposure:  v.Atmosphere.ToneMappingExposure,
			EnvironmentIntensity: v.Atmosphere.EnvironmentIntensity,
		}
		if v.Atmosphere.Fog != nil {
			a.Fog = &protocol.StageFogPayload{
				Color: v.Atmosphere.Fog.Color,
				Near:  v.Atmosphere.Fog.Near,
				Far:   v.Atmosphere.Fog.Far,
			}
		}
		if v.Atmosphere.Bloom != nil {
			a.Bloom = &protocol.StageBloomPayload{
				Enabled:   v.Atmosphere.Bloom.Enabled,
				Threshold: v.Atmosphere.Bloom.Threshold,
				Strength:  v.Atmosphere.Bloom.Strength,
				Radius:    v.Atmosphere.Bloom.Radius,
			}
		}
		out.Atmosphere = a
	}
	return out
}

func mapInteractionAction(action gameevents.InteractionAction) (protocol.Action, bool) {
	switch action {
	case gameevents.InteractionDoorOpen:
		return protocol.ActionDoorOpen, true
	case gameevents.InteractionDoorClose:
		return protocol.ActionDoorClose, true
	case gameevents.InteractionNPCTalk:
		return protocol.ActionNPCTalk, true
	case gameevents.InteractionTargetAttack:
		return protocol.ActionTargetAttack, true
	case gameevents.InteractionItemPickup:
		return protocol.ActionItemPickup, true
	case gameevents.InteractionContainerOpen:
		return protocol.ActionContainerOpen, true
	case gameevents.InteractionMerchantOpen:
		return protocol.ActionMerchantOpen, true
	case gameevents.InteractionContemplationOpen:
		return protocol.ActionContemplationOpen, true
	default:
		return "", false
	}
}
