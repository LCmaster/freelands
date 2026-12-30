import * as THREE from 'three';
import {
	appearanceMeshKey,
	normalizeAppearance,
	type CharacterAppearance
} from '../character-appearance';
import { CHARACTER_ANIMATIONS_ASSET, resolveCharacterModel } from '../character-registry';
import {
	applyAppearanceColors,
	disposeModularCharacterMaterials,
	instantiateCharacterModel,
	instantiateModularCharacter,
	loadCharacterAnimations
} from '../character-visual-loader';
import { resolveVisualAssetUrl } from '../stage-registry';
import {
	getEntityVisualMeta,
	shouldHideProceduralShell,
	type ClickColliderSpec,
	type EntityVisualMeta
} from '../entity-visuals';
import type { EntitySnapshot } from '../types';
import { installCameraOcclusion } from './camera-occlusion';
import {
	createBuildingMesh,
	createCreatureMesh,
	createHumanoidFallback,
	createWorldItemMesh,
	type ProceduralVisualHandle
} from './procedural-meshes';
import { HitPopupManager, NameplateSprite } from './sprite-overlays';

const CORPSE_REST_SECONDS = 5;
const CORPSE_SINK_SECONDS = 2;

const noopRaycast = () => {};
const sharedColliderMat = new THREE.MeshBasicMaterial({
	transparent: true,
	opacity: 0,
	depthWrite: false,
	colorWrite: false
});

function hashPhase(id: string): number {
	let h = 2166136261;
	for (let i = 0; i < id.length; i++) {
		h ^= id.charCodeAt(i);
		h = Math.imul(h, 16777619);
	}
	return ((h >>> 0) % 1000) / 1000;
}

function colliderKey(spec: ClickColliderSpec): string {
	return spec.shape === 'cylinder'
		? `cyl:${spec.radius}:${spec.height}:${spec.yOffset}`
		: `box:${spec.width}:${spec.height}:${spec.depth}:${spec.yOffset}`;
}

export interface EntitySyncState {
	entity: EntitySnapshot;
	isLocalPlayer: boolean;
	inRange: boolean;
	isPrimaryTarget: boolean;
	isPendingTarget: boolean;
	isAttackTarget: boolean;
	hovered: boolean;
	interactive: boolean;
	lastHit?: { damage: number; seq: number };
	lastAttack?: { seq: number };
	apiBaseUrl?: string;
	hideAuthoredShells: boolean;
	shadowsEnabled: boolean;
}

export class EntityView {
	readonly id: string;
	readonly group = new THREE.Group();

	entity: EntitySnapshot;
	meta: EntityVisualMeta;
	colliderMesh: THREE.Mesh | null = null;

	private readonly nameplate = new NameplateSprite();
	private readonly hitPopups = new HitPopupManager();

	private readonly targetPos = new THREE.Vector3();
	private readonly targetQuat = new THREE.Quaternion();
	private readonly prevPos = new THREE.Vector3();

	private initialized = false;
	private doorInitialized = false;
	private targetDoorAngle = 0;
	private deadElapsed = 0;
	private isSinking = false;
	private moveSpeed = 0;
	private shadowsEnabled = true;

	private visualKindKey = '';
	private proceduralHandle: ProceduralVisualHandle | null = null;
	private fallbackHandle: ProceduralVisualHandle | null = null;

	// Humanoid GLB + animation state
	private loadedCharKey = '';
	private charLoadSeq = 0;
	private modelRoot: THREE.Group | null = null;
	private mixer: THREE.AnimationMixer | null = null;
	private actions: Record<string, THREE.AnimationAction> = {};
	private defaultIdleClip = 'Idle_Loop';
	private useSwordCombat = false;
	private currentBaseClip = '';
	private activeOneShot: THREE.AnimationAction | null = null;
	private oneShotRemaining = 0;
	private isShowingDeath = false;
	private isHumanoid = false;
	private activeAppearance: CharacterAppearance | null = null;

	private trackedHitSeq = -1;
	private trackedAttackSeq = -1;
	private activeColliderKey = '';

	// Indicator rings
	private highlightRing: THREE.Mesh;
	private highlightRingMat: THREE.MeshBasicMaterial;
	private rangeRing: THREE.Mesh;
	private rangeRingMat: THREE.MeshBasicMaterial;
	private rangeRingRadius = 0;
	private attackRing: THREE.Mesh;
	private highlightPulseTime = 0;
	private attackPulseTime = 0;
	private isPendingTarget = false;
	private isAttackTarget = false;
	private baseRingOpacity = 0.45;

	constructor(initial: EntitySyncState) {
		this.id = initial.entity.id;
		this.group.name = this.id;
		this.entity = initial.entity;
		this.shadowsEnabled = initial.shadowsEnabled;
		this.meta = getEntityVisualMeta(initial.entity, initial.isLocalPlayer);

		this.highlightRingMat = new THREE.MeshBasicMaterial({
			color: '#34d399',
			transparent: true,
			opacity: 0.45,
			side: THREE.DoubleSide
		});
		this.highlightRing = new THREE.Mesh(
			new THREE.RingGeometry(0.95, 1.2, 32),
			this.highlightRingMat
		);
		this.highlightRing.position.y = 0.04;
		this.highlightRing.rotation.x = -Math.PI / 2;
		this.highlightRing.raycast = noopRaycast;
		this.highlightRing.visible = false;

		this.rangeRingMat = new THREE.MeshBasicMaterial({
			color: '#34d399',
			transparent: true,
			opacity: 0.22,
			side: THREE.DoubleSide
		});
		this.rangeRing = new THREE.Mesh(new THREE.RingGeometry(2.92, 3.0, 48), this.rangeRingMat);
		this.rangeRing.position.y = 0.03;
		this.rangeRing.rotation.x = -Math.PI / 2;
		this.rangeRing.raycast = noopRaycast;
		this.rangeRing.visible = false;

		this.attackRing = new THREE.Mesh(
			new THREE.RingGeometry(0.72, 0.94, 32),
			new THREE.MeshBasicMaterial({
				color: '#dc2626',
				transparent: true,
				opacity: 0.92,
				side: THREE.DoubleSide
			})
		);
		this.attackRing.position.y = 0.055;
		this.attackRing.rotation.x = -Math.PI / 2;
		this.attackRing.raycast = noopRaycast;
		this.attackRing.visible = false;

		this.group.add(
			this.nameplate.sprite,
			this.hitPopups.group,
			this.highlightRing,
			this.rangeRing,
			this.attackRing
		);

		this.sync(initial);
	}

	sync(state: EntitySyncState): void {
		const { entity, isLocalPlayer } = state;
		this.entity = entity;
		this.meta = getEntityVisualMeta(entity, isLocalPlayer);
		this.targetDoorAngle = entity.door?.is_open ? -Math.PI * 0.47 : 0;
		this.isPendingTarget = state.isPendingTarget;
		this.isAttackTarget = state.isAttackTarget;

		this.targetPos.set(entity.position.x, entity.position.y, entity.position.z);
		this.targetQuat.set(entity.rotation.x, entity.rotation.y, entity.rotation.z, entity.rotation.w);
		if (!this.initialized) {
			this.group.position.copy(this.targetPos);
			this.group.quaternion.copy(this.targetQuat);
			this.prevPos.copy(this.targetPos);
			this.initialized = true;
		}

		// Sync visual representation
		const hideShell = shouldHideProceduralShell(entity, this.meta, state.hideAuthoredShells);
		if (entity.kind === 'player') {
			this.isHumanoid = true;
			this.defaultIdleClip = 'Idle_Loop';
			this.useSwordCombat = true;
			this.clearProcedural();
			const appearance = normalizeAppearance(entity.appearance);
			const animUrl =
				resolveVisualAssetUrl(CHARACTER_ANIMATIONS_ASSET, state.apiBaseUrl) ??
				CHARACTER_ANIMATIONS_ASSET;
			this.ensureModularHumanoid(appearance, animUrl, state.apiBaseUrl);
		} else {
			const charSpec =
				entity.kind === 'npc'
					? resolveCharacterModel(entity, isLocalPlayer, state.apiBaseUrl)
					: null;

			if (charSpec) {
				this.isHumanoid = true;
				this.defaultIdleClip = charSpec.defaultIdleClip;
				this.useSwordCombat = charSpec.useSwordCombat;
				this.clearProcedural();
				this.ensureHumanoid(charSpec.assetUrl, charSpec.animationsUrl);
			} else {
				this.isHumanoid = false;
				this.clearHumanoid();

				const nextKindKey =
					entity.kind === 'creature'
						? `creature:${this.meta.creatureVariant}`
						: entity.kind === 'item' || this.meta.isLootBag
							? `item:${this.meta.isLootBag ? 'loot_bag' : 'item'}`
							: hideShell
								? 'hidden'
								: `building:${entity.kind}:${entity.archetype_id ?? ''}:${this.meta.isDoor ? 'door' : ''}`;

				if (nextKindKey !== this.visualKindKey) {
					this.clearProcedural();
					this.visualKindKey = nextKindKey;
					if (entity.kind === 'creature') {
						this.proceduralHandle = createCreatureMesh(this.meta.creatureVariant);
					} else if (entity.kind === 'item' || this.meta.isLootBag) {
						this.proceduralHandle = createWorldItemMesh(
							this.meta.isLootBag ? 'loot_bag' : 'item'
						);
					} else if (!hideShell) {
						this.proceduralHandle = createBuildingMesh(entity, this.meta);
						if (entity.kind === 'location') {
							installCameraOcclusion(this.proceduralHandle.group);
						}
					}
					if (this.proceduralHandle) {
						this.group.add(this.proceduralHandle.group);
						this.applyShadowFlagToObject(this.proceduralHandle.group, state.shadowsEnabled);
						if (this.proceduralHandle.doorPivot && !this.doorInitialized) {
							this.proceduralHandle.doorPivot.rotation.y = this.targetDoorAngle;
							this.doorInitialized = true;
						}
					}
				}
				this.proceduralHandle?.setDead?.(this.meta.isEntityDead);
			}
		}

		if (this.fallbackHandle) {
			this.fallbackHandle.setDead?.(this.meta.isEntityDead);
		}

		if (this.shadowsEnabled !== state.shadowsEnabled) {
			this.setShadowsEnabled(state.shadowsEnabled);
		}

		// Click collider
		const wantsCollider = Boolean(
			entity.interactable && !this.meta.isEntityDead && state.interactive
		);
		this.syncCollider(wantsCollider, this.meta.clickCollider);

		// Nameplate
		const showNameplate =
			this.meta.showBaseNameplate && !(entity.kind === 'creature' && this.isSinking);
		this.nameplate.update(
			showNameplate,
			entity.name,
			entity.health,
			isLocalPlayer,
			this.meta.nameplateY
		);

		// Rings
		const showRing =
			state.inRange || state.hovered || state.isPrimaryTarget || state.isPendingTarget;
		this.baseRingOpacity =
			state.hovered || state.isPrimaryTarget || state.isPendingTarget ? 0.9 : 0.45;
		const ringColor = state.inRange
			? this.meta.isAttackable
				? state.hovered || state.isPrimaryTarget
					? '#ef4444'
					: '#f87171'
				: state.hovered || state.isPrimaryTarget
					? '#10b981'
					: '#34d399'
			: this.meta.isAttackable
				? '#fb923c'
				: '#38bdf8';

		this.highlightRing.visible = showRing && !this.meta.isEntityDead;
		this.highlightRingMat.color.set(ringColor);
		this.highlightRingMat.opacity = this.baseRingOpacity;

		const showRange = Boolean(
			state.hovered && state.interactive && entity.interactable && !this.meta.isEntityDead
		);
		this.rangeRing.visible = showRange;
		if (showRange && entity.interactable) {
			this.rangeRingMat.color.set(ringColor);
			const radius = entity.interactable.range;
			if (radius !== this.rangeRingRadius) {
				this.rangeRingRadius = radius;
				this.rangeRing.geometry.dispose();
				this.rangeRing.geometry = new THREE.RingGeometry(Math.max(radius - 0.08, 0.2), radius, 48);
			}
		}

		this.attackRing.visible = this.isAttackTarget && !this.meta.isEntityDead;

		// Hit / Attack one-shots & floating damage popups
		if (this.meta.isEntityDead) {
			this.hitPopups.clear();
			if (state.lastHit) this.trackedHitSeq = state.lastHit.seq;
		} else if (state.lastHit && state.lastHit.seq !== this.trackedHitSeq) {
			const isInitial = this.trackedHitSeq === -1;
			this.trackedHitSeq = state.lastHit.seq;
			if (!isInitial) {
				this.hitPopups.spawn(state.lastHit.damage, this.meta.hitY);
				this.triggerOneShot('Hit_Chest', 0.1);
			}
		}

		if (state.lastAttack && state.lastAttack.seq !== this.trackedAttackSeq) {
			const isInitial = this.trackedAttackSeq === -1;
			this.trackedAttackSeq = state.lastAttack.seq;
			if (!isInitial && !this.meta.isEntityDead) {
				this.triggerOneShot(this.useSwordCombat ? 'Sword_Attack' : 'Punch_Jab', 0.1);
			}
		}
	}

	setShadowsEnabled(enabled: boolean): void {
		this.shadowsEnabled = enabled;
		if (this.modelRoot) {
			this.applyShadowFlagToObject(this.modelRoot, enabled);
		}
		if (this.fallbackHandle) {
			this.applyShadowFlagToObject(this.fallbackHandle.group, enabled);
		}
		if (this.proceduralHandle) {
			this.applyShadowFlagToObject(this.proceduralHandle.group, enabled);
		}
	}

	private applyShadowFlagToObject(root: THREE.Object3D, enabled: boolean): void {
		root.traverse((obj) => {
			if (obj instanceof THREE.Mesh) {
				if (enabled) {
					obj.castShadow = true;
					obj.receiveShadow = true;
				} else {
					obj.castShadow = false;
					obj.receiveShadow = false;
				}
			}
		});
	}

	private syncCollider(active: boolean, spec: ClickColliderSpec): void {
		if (!active) {
			if (this.colliderMesh) {
				this.group.remove(this.colliderMesh);
				this.colliderMesh.geometry.dispose();
				this.colliderMesh = null;
				this.activeColliderKey = '';
			}
			return;
		}
		const key = colliderKey(spec);
		if (this.colliderMesh && this.activeColliderKey === key) {
			return;
		}
		if (this.colliderMesh) {
			this.group.remove(this.colliderMesh);
			this.colliderMesh.geometry.dispose();
		}
		const geom =
			spec.shape === 'cylinder'
				? new THREE.CylinderGeometry(spec.radius, spec.radius, spec.height, 12)
				: new THREE.BoxGeometry(spec.width, spec.height, spec.depth);
		const mesh = new THREE.Mesh(geom, sharedColliderMat);
		mesh.position.y = spec.yOffset;
		mesh.userData.entityId = this.id;
		this.group.add(mesh);
		this.colliderMesh = mesh;
		this.activeColliderKey = key;
	}

	private ensureModularHumanoid(
		appearance: CharacterAppearance,
		animationsUrl: string,
		apiBaseUrl?: string
	): void {
		const nextKey = `mod|${appearanceMeshKey(appearance)}|${animationsUrl}`;
		this.activeAppearance = appearance;
		if (nextKey === this.loadedCharKey) {
			if (this.modelRoot) {
				applyAppearanceColors(this.modelRoot, appearance);
			}
			return;
		}
		this.clearHumanoid();
		this.loadedCharKey = nextKey;
		this.activeAppearance = appearance;
		const seq = ++this.charLoadSeq;

		this.fallbackHandle = createHumanoidFallback(this.meta.bodyColor, this.meta.headColor);
		this.fallbackHandle.setDead?.(this.meta.isEntityDead);
		this.applyShadowFlagToObject(this.fallbackHandle.group, this.shadowsEnabled);
		this.group.add(this.fallbackHandle.group);

		const idleClip = this.defaultIdleClip;
		Promise.all([
			instantiateModularCharacter(appearance, apiBaseUrl),
			loadCharacterAnimations(animationsUrl)
		])
			.then(([instance, clips]) => {
				if (seq !== this.charLoadSeq) {
					disposeModularCharacterMaterials(instance);
					return;
				}
				this.clearFallback();
				if (this.activeAppearance) {
					applyAppearanceColors(instance, this.activeAppearance);
				}
				this.modelRoot = instance;
				this.applyShadowFlagToObject(instance, this.shadowsEnabled);
				this.group.add(instance);

				this.mixer = new THREE.AnimationMixer(instance);
				this.actions = {};
				for (const [name, clip] of clips.entries()) {
					this.actions[name] = this.mixer.clipAction(clip);
				}

				if (this.meta.isEntityDead) {
					const death = this.actions['Death01'];
					if (death) {
						death.reset();
						death.setLoop(THREE.LoopOnce, 1);
						death.clampWhenFinished = true;
						death.play();
						death.time = death.getClip().duration;
						this.isShowingDeath = true;
					}
				} else {
					this.playLoopClip(idleClip, 0.0, true);
				}
				this.mixer.update(0);
			})
			.catch(() => {
				// Keep stacked-cube fallback visible if character fetch fails.
			});
	}

	private ensureHumanoid(assetUrl: string, animationsUrl: string): void {
		const nextKey = `${assetUrl}|${animationsUrl}`;
		if (nextKey === this.loadedCharKey) {
			return;
		}
		this.clearHumanoid();
		this.loadedCharKey = nextKey;
		const seq = ++this.charLoadSeq;

		this.fallbackHandle = createHumanoidFallback(this.meta.bodyColor, this.meta.headColor);
		this.fallbackHandle.setDead?.(this.meta.isEntityDead);
		this.applyShadowFlagToObject(this.fallbackHandle.group, this.shadowsEnabled);
		this.group.add(this.fallbackHandle.group);

		const idleClip = this.defaultIdleClip;
		Promise.all([instantiateCharacterModel(assetUrl), loadCharacterAnimations(animationsUrl)])
			.then(([instance, clips]) => {
				if (seq !== this.charLoadSeq) return;
				this.clearFallback();
				this.modelRoot = instance;
				this.applyShadowFlagToObject(instance, this.shadowsEnabled);
				this.group.add(instance);

				this.mixer = new THREE.AnimationMixer(instance);
				this.actions = {};
				for (const [name, clip] of clips.entries()) {
					this.actions[name] = this.mixer.clipAction(clip);
				}

				if (this.meta.isEntityDead) {
					const death = this.actions['Death01'];
					if (death) {
						death.reset();
						death.setLoop(THREE.LoopOnce, 1);
						death.clampWhenFinished = true;
						death.play();
						death.time = death.getClip().duration;
						this.isShowingDeath = true;
					}
				} else {
					this.playLoopClip(idleClip, 0.0, true);
				}
				this.mixer.update(0);
			})
			.catch(() => {
				// Keep stacked-cube fallback visible if character fetch fails.
			});
	}

	private playLoopClip(clipName: string, fadeSec = 0.18, seedPhase = false): void {
		const next = this.actions[clipName] ?? this.actions['Idle_Loop'];
		if (!next) return;
		if (this.currentBaseClip === next.getClip().name && !this.isShowingDeath) return;

		const prev = this.currentBaseClip ? this.actions[this.currentBaseClip] : undefined;
		next.reset();
		next.setLoop(THREE.LoopRepeat, Infinity);
		next.clampWhenFinished = false;
		next.enabled = true;
		next.setEffectiveWeight(1);
		if (seedPhase) {
			next.time = next.getClip().duration * hashPhase(this.id);
		}
		next.play();
		if (prev && prev !== next) {
			prev.crossFadeTo(next, fadeSec, false);
		}
		this.currentBaseClip = next.getClip().name;
		this.isShowingDeath = false;
	}

	private triggerOneShot(clipName: string, fadeSec = 0.1): void {
		if (this.meta.isEntityDead || this.isShowingDeath) return;
		const next = this.actions[clipName];
		if (!next) return;

		if (this.activeOneShot && this.activeOneShot !== next) {
			this.activeOneShot.fadeOut(fadeSec);
		}
		const base = this.currentBaseClip ? this.actions[this.currentBaseClip] : undefined;
		if (base && base !== next) {
			base.fadeOut(fadeSec);
		}

		next.reset();
		next.setLoop(THREE.LoopOnce, 1);
		next.clampWhenFinished = false;
		next.enabled = true;
		next.setEffectiveWeight(1);
		next.fadeIn(fadeSec).play();
		this.activeOneShot = next;
		this.oneShotRemaining = Math.max(0.15, next.getClip().duration - fadeSec);
	}

	get hasCharacterModel(): boolean {
		return this.isHumanoid;
	}

	update(delta: number): boolean {
		// Smooth transform interpolation
		const alpha = 1 - Math.exp(-15 * delta);
		this.prevPos.copy(this.group.position);
		this.group.position.lerp(this.targetPos, alpha);
		this.group.quaternion.slerp(this.targetQuat, alpha);

		if (delta > 1e-4) {
			const instSpeed =
				Math.hypot(this.group.position.x - this.prevPos.x, this.group.position.z - this.prevPos.z) /
				delta;
			const smooth = 1 - Math.exp(-10 * delta);
			const nextSpeed = this.moveSpeed + (instSpeed - this.moveSpeed) * smooth;
			this.moveSpeed = nextSpeed < 0.05 ? 0 : nextSpeed;
		}

		// Door pivot swing
		if (this.proceduralHandle?.doorPivot) {
			if (!this.doorInitialized) {
				this.proceduralHandle.doorPivot.rotation.y = this.targetDoorAngle;
				this.doorInitialized = true;
			} else {
				const doorAlpha = 1 - Math.exp(-10 * delta);
				this.proceduralHandle.doorPivot.rotation.y +=
					(this.targetDoorAngle - this.proceduralHandle.doorPivot.rotation.y) * doorAlpha;
			}
		}

		// Creature corpse sink
		if (this.entity.kind === 'creature' && this.meta.isEntityDead) {
			this.deadElapsed += delta;
			const sinkProgress =
				this.deadElapsed > CORPSE_REST_SECONDS
					? Math.min(1, (this.deadElapsed - CORPSE_REST_SECONDS) / CORPSE_SINK_SECONDS)
					: 0;
			if (this.proceduralHandle?.creatureGroup) {
				this.proceduralHandle.creatureGroup.position.y =
					this.meta.baseDeadY - sinkProgress * this.meta.sinkDepth;
			}
			if (sinkProgress > 0 && !this.isSinking) {
				this.isSinking = true;
				this.nameplate.sprite.visible = false;
			}
		} else {
			this.deadElapsed = 0;
			if (this.isSinking) {
				this.isSinking = false;
			}
			if (this.proceduralHandle?.creatureGroup) {
				this.proceduralHandle.creatureGroup.position.y = 0;
			}
		}

		// Ring pulses
		if (this.highlightRing.visible) {
			if (this.isPendingTarget) {
				this.highlightPulseTime += delta;
				const wave = Math.sin(this.highlightPulseTime * 6);
				this.highlightRing.scale.setScalar(1 + 0.08 * wave);
				this.highlightRingMat.opacity = 0.65 + 0.25 * wave;
			} else if (this.highlightPulseTime !== 0) {
				this.highlightPulseTime = 0;
				this.highlightRing.scale.setScalar(1);
				this.highlightRingMat.opacity = this.baseRingOpacity;
			}
		}

		if (this.attackRing.visible) {
			this.attackPulseTime += delta * 4.5;
			const s = 1 + Math.sin(this.attackPulseTime) * 0.08;
			this.attackRing.scale.set(s, s, 1);
		}

		// Floating hit popups
		this.hitPopups.update(delta);

		// Update AnimationMixer for every mounted character (no frustum/distance culling)
		if (!this.mixer) return false;

		if (this.meta.isEntityDead) {
			if (!this.isShowingDeath) {
				const death = this.actions['Death01'];
				if (death) {
					const prev =
						this.activeOneShot ?? (this.currentBaseClip ? this.actions[this.currentBaseClip] : null);
					death.reset();
					death.setLoop(THREE.LoopOnce, 1);
					death.clampWhenFinished = true;
					death.enabled = true;
					death.setEffectiveWeight(1);
					death.play();
					if (prev && prev !== death) {
						prev.crossFadeTo(death, 0.16, false);
					}
					this.activeOneShot = null;
					this.oneShotRemaining = 0;
					this.isShowingDeath = true;
				}
			}
			this.mixer.update(delta);
			return true;
		}

		if (this.activeOneShot) {
			this.oneShotRemaining -= delta;
			if (this.oneShotRemaining <= 0) {
				const desired =
					this.moveSpeed > 2.6
						? 'Jog_Fwd_Loop'
						: this.moveSpeed > 0.25
							? 'Walk_Loop'
							: this.defaultIdleClip;
				const next = this.actions[desired] ?? this.actions['Idle_Loop'];
				if (next) {
					next.reset();
					next.setLoop(THREE.LoopRepeat, Infinity);
					next.enabled = true;
					next.setEffectiveWeight(1);
					next.fadeIn(0.14).play();
					this.currentBaseClip = next.getClip().name;
				}
				this.activeOneShot.fadeOut(0.14);
				this.activeOneShot = null;
				this.oneShotRemaining = 0;
			}
		} else {
			const desired =
				this.moveSpeed > 2.6
					? 'Jog_Fwd_Loop'
					: this.moveSpeed > 0.25
						? 'Walk_Loop'
						: this.defaultIdleClip;
			this.playLoopClip(desired, 0.18, false);
		}

		this.mixer.update(delta);
		return true;
	}

	private clearFallback(): void {
		if (this.fallbackHandle) {
			this.group.remove(this.fallbackHandle.group);
			this.fallbackHandle.dispose();
			this.fallbackHandle = null;
		}
	}

	private clearProcedural(): void {
		if (this.proceduralHandle) {
			this.group.remove(this.proceduralHandle.group);
			this.proceduralHandle.dispose();
			this.proceduralHandle = null;
		}
		this.visualKindKey = '';
		this.doorInitialized = false;
	}

	private clearHumanoid(): void {
		this.charLoadSeq++;
		this.loadedCharKey = '';
		this.clearFallback();
		if (this.mixer && this.modelRoot) {
			this.mixer.stopAllAction();
			this.mixer.uncacheRoot(this.modelRoot);
		}
		if (this.modelRoot) {
			disposeModularCharacterMaterials(this.modelRoot);
			this.group.remove(this.modelRoot);
			this.modelRoot = null;
		}
		this.activeAppearance = null;
		this.mixer = null;
		this.actions = {};
		this.currentBaseClip = '';
		this.activeOneShot = null;
		this.oneShotRemaining = 0;
		this.isShowingDeath = false;
	}

	dispose(): void {
		this.clearHumanoid();
		this.clearProcedural();
		this.syncCollider(false, this.meta.clickCollider);
		this.nameplate.dispose();
		this.hitPopups.dispose();
		this.highlightRing.geometry.dispose();
		this.highlightRingMat.dispose();
		this.rangeRing.geometry.dispose();
		this.rangeRingMat.dispose();
		this.attackRing.geometry.dispose();
		(this.attackRing.material as THREE.Material).dispose();
	}
}
