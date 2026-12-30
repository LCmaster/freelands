import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import { EffectComposer } from 'three/examples/jsm/postprocessing/EffectComposer.js';
import { OutputPass } from 'three/examples/jsm/postprocessing/OutputPass.js';
import { RenderPass } from 'three/examples/jsm/postprocessing/RenderPass.js';
import { UnrealBloomPass } from 'three/examples/jsm/postprocessing/UnrealBloomPass.js';
import { ApproachController, distanceXZ } from '../approach';
import { upgradeCoastalWaterMaterials } from '../coastal-water';
import {
	DEFAULT_GRAPHICS_QUALITY,
	getGraphicsPreset,
	type GraphicsPresetConfig,
	type GraphicsQuality
} from '../graphics-settings';
import {
	getEntityActions,
	resolveEntityLeftClick,
	updateHoveredInteractable,
	type HoveredInteractable
} from '../interaction-ui';
import { createSkyEnvironmentTexture, type SkyEnvironmentHandle } from '../stage-postprocessing';
import {
	boundsCenter,
	boundsSpan,
	stageBoundsFromSize,
	type StagePresentationConfig
} from '../stage-registry';
import {
	applyStageShadowPolicy,
	collectWalkableTargets,
	isWalkableVisualClickHit,
	loadStageVisualAsset
} from '../stage-visual-loader';
import type { EntitySnapshot } from '../types';
import {
	disableCameraOcclusion,
	getSharedCameraOcclusionUniforms,
	installCameraOcclusion,
	updateCameraOcclusionUniforms
} from './camera-occlusion';
import {
	computeCameraBasePolar,
	computeZoomCurvePolar,
	computeZoomFocusLift,
	computeZoomProgress
} from './camera-zoom-curve';
import { EntityView } from './entity-view';
import { PerfMonitor, type PerfStatsSnapshot } from './perf-stats';

const MAX_INTERACT_ELEVATION_DELTA = 2.0;
const CLICK_DRAG_THRESHOLD_PX = 6;
const noopRaycast = () => {};

export interface StageEngineOptions {
	container: HTMLElement;
	graphicsQuality?: GraphicsQuality;
	onMove?: (x: number, z: number, y?: number) => void;
	onInteract?: (action: string, targetId: string) => void;
	onHoverInteractable?: (hovered: HoveredInteractable | null) => void;
	onPerfStats?: (stats: PerfStatsSnapshot) => void;
}

export interface StageEngineSyncState {
	entities: EntitySnapshot[];
	localEntityId: string;
	attackTargetId: string;
	recentHits: Record<string, { damage: number; seq: number }>;
	recentAttacks: Record<string, { seq: number }>;
	apiBaseUrl?: string;
	stageSize: number;
	stageId: string;
	stageConfig?: StagePresentationConfig;
	interactive: boolean;
	graphicsQuality?: GraphicsQuality;
}

export class StageEngine {
	private readonly container: HTMLElement;
	private readonly renderer: THREE.WebGLRenderer;
	private readonly scene = new THREE.Scene();
	private readonly camera: THREE.OrthographicCamera;
	private readonly controls: OrbitControls;
	private readonly raycaster = new THREE.Raycaster();
	private readonly pointerNdc = new THREE.Vector2();
	private readonly resizeObserver: ResizeObserver;

	private readonly hemiLight: THREE.HemisphereLight;
	private readonly dirLight: THREE.DirectionalLight;
	private readonly dirLightTarget = new THREE.Object3D();
	private pointLights: THREE.PointLight[] = [];

	private readonly stageGroup = new THREE.Group();
	private readonly entitiesGroup = new THREE.Group();
	private readonly moveMarker: THREE.Mesh;

	private readonly entityViews = new Map<string, EntityView>();
	private readonly approach = new ApproachController();
	private readonly perfMonitor = new PerfMonitor();

	private readonly targetFocus = new THREE.Vector3();
	private readonly currentFocus = new THREE.Vector3();
	private readonly focusDelta = new THREE.Vector3();
	private readonly cameraTarget = new THREE.Vector3();
	private readonly snappedFocus = new THREE.Vector3();
	private readonly occlusionFallbackFeet = new THREE.Vector3();
	private readonly occlusionUniforms = getSharedCameraOcclusionUniforms();

	private onMove?: (x: number, z: number, y?: number) => void;
	private onInteract?: (action: string, targetId: string) => void;
	private onHoverInteractable?: (hovered: HoveredInteractable | null) => void;
	private onPerfStats?: (stats: PerfStatsSnapshot) => void;

	private quality: GraphicsQuality = DEFAULT_GRAPHICS_QUALITY;
	private preset: GraphicsPresetConfig = getGraphicsPreset(DEFAULT_GRAPHICS_QUALITY);
	private activeConfig: StagePresentationConfig;
	private stageKey = '';
	private stageLoadSeq = 0;
	private legacyGroup: THREE.Group | null = null;
	private authoredRoot: THREE.Group | null = null;
	private walkableTargets: THREE.Object3D[] = [];
	private interactableColliders: THREE.Object3D[] = [];
	private waterMaterials: THREE.ShaderMaterial[] = [];

	private envHandle: SkyEnvironmentHandle | null = null;
	private envKey = '';
	private composer: EffectComposer | null = null;
	private composerRT: THREE.WebGLRenderTarget | null = null;
	private renderPass: RenderPass | null = null;
	private bloomPass: UnrealBloomPass | null = null;

	private entities: EntitySnapshot[] = [];
	private localEntityId = '';
	private attackTargetId = '';
	private recentHits: Record<string, { damage: number; seq: number }> = {};
	private recentAttacks: Record<string, { seq: number }> = {};
	private apiBaseUrl?: string;
	private interactive = false;
	private hoveredInteractable: HoveredInteractable | null = null;
	private nearestInteractableId = '';
	private pendingTargetId = '';
	private trackedLocalEntityId = '';

	private focusInitialized = false;
	private hasLocalPlayer = false;
	private basePolarAngle = 0.955;
	private currentPolarAngle = 0.955;
	private markerHideAt = 0;
	private pointerDownPos: { x: number; y: number; button: number } | null = null;
	private width = 1;
	private height = 1;
	private rafId: number | null = null;
	private lastFrameTime = performance.now();
	private disposed = false;

	constructor(options: StageEngineOptions) {
		this.container = options.container;
		this.onMove = options.onMove;
		this.onInteract = options.onInteract;
		this.onHoverInteractable = options.onHoverInteractable;
		this.onPerfStats = options.onPerfStats;

		this.quality = options.graphicsQuality ?? DEFAULT_GRAPHICS_QUALITY;
		this.preset = getGraphicsPreset(this.quality);

		this.activeConfig = {
			id: '',
			slug: 'default',
			bounds: stageBoundsFromSize(40),
			hideAuthoredShells: false,
			backgroundColor: '#dbeafe',
			camera: {
				offset: [35, 35, 35],
				viewSpan: 34,
				near: 0.1,
				far: 250,
				minZoom: 48,
				maxZoom: 96,
				shadowExtent: 40
			}
		};

		this.renderer = new THREE.WebGLRenderer({
			antialias: true,
			powerPreference: 'high-performance'
		});
		this.renderer.outputColorSpace = THREE.SRGBColorSpace;
		this.renderer.toneMapping = THREE.ACESFilmicToneMapping;
		this.renderer.shadowMap.enabled = this.preset.shadowsEnabled;
		this.renderer.shadowMap.type = THREE.PCFSoftShadowMap;
		this.renderer.domElement.style.display = 'block';
		this.renderer.domElement.style.width = '100%';
		this.renderer.domElement.style.height = '100%';
		this.container.appendChild(this.renderer.domElement);

		this.width = Math.max(1, this.container.clientWidth || 640);
		this.height = Math.max(1, this.container.clientHeight || 480);

		const halfW = this.width * 0.5;
		const halfH = this.height * 0.5;
		this.camera = new THREE.OrthographicCamera(-halfW, halfW, halfH, -halfH, 0.5, 600);

		this.controls = new OrbitControls(this.camera, this.renderer.domElement);
		this.controls.enableDamping = true;
		this.controls.dampingFactor = 0.08;
		this.controls.enablePan = false;
		this.controls.minPolarAngle = 0.35;
		this.controls.maxPolarAngle = Math.PI / 2.2;
		this.controls.mouseButtons = {
			LEFT: null,
			MIDDLE: THREE.MOUSE.ROTATE,
			RIGHT: THREE.MOUSE.ROTATE
		};

		this.hemiLight = new THREE.HemisphereLight('#f8fafc', '#4d7c0f', 0.9);
		this.dirLight = new THREE.DirectionalLight('#ffffff', 1.15);
		this.dirLight.castShadow = this.preset.shadowsEnabled;
		this.dirLight.shadow.mapSize.set(this.preset.shadowMapSize, this.preset.shadowMapSize);
		this.dirLight.shadow.bias = -0.0005;
		this.dirLight.shadow.normalBias = 0.03;
		this.dirLight.target = this.dirLightTarget;

		this.scene.add(this.hemiLight, this.dirLight, this.dirLightTarget);
		this.scene.add(this.stageGroup, this.entitiesGroup);

		this.moveMarker = new THREE.Mesh(
			new THREE.RingGeometry(0.4, 0.65, 24),
			new THREE.MeshBasicMaterial({ color: '#4f46e5', side: THREE.DoubleSide })
		);
		this.moveMarker.rotation.x = -Math.PI / 2;
		this.moveMarker.visible = false;
		this.moveMarker.raycast = noopRaycast;
		this.scene.add(this.moveMarker);

		this.resizeObserver = new ResizeObserver(() => this.handleResize());
		this.resizeObserver.observe(this.container);
		this.handleResize();

		this.renderer.domElement.addEventListener('pointermove', this.handlePointerMove);
		this.renderer.domElement.addEventListener('pointerdown', this.handlePointerDown);
		this.renderer.domElement.addEventListener('pointerup', this.handlePointerUp);
		this.renderer.domElement.addEventListener('pointerleave', this.handlePointerLeave);
		window.addEventListener('keydown', this.handleKeyDown);

		this.lastFrameTime = performance.now();
		this.loop();
	}

	setCallbacks(callbacks: {
		onMove?: (x: number, z: number, y?: number) => void;
		onInteract?: (action: string, targetId: string) => void;
		onHoverInteractable?: (hovered: HoveredInteractable | null) => void;
		onPerfStats?: (stats: PerfStatsSnapshot) => void;
	}): void {
		this.onMove = callbacks.onMove;
		this.onInteract = callbacks.onInteract;
		this.onHoverInteractable = callbacks.onHoverInteractable;
		this.onPerfStats = callbacks.onPerfStats;
	}

	sync(state: StageEngineSyncState): void {
		if (this.disposed) return;

		const nextQuality = state.graphicsQuality ?? DEFAULT_GRAPHICS_QUALITY;
		if (nextQuality !== this.quality) {
			this.quality = nextQuality;
			this.preset = getGraphicsPreset(nextQuality);
			this.applyGraphicsPreset();
		}

		const nextConfig: StagePresentationConfig = state.stageConfig ?? {
			id: state.stageId,
			slug: 'default',
			bounds: stageBoundsFromSize(state.stageSize),
			visualAssetUrl: undefined,
			hideAuthoredShells: false,
			backgroundColor: '#dbeafe',
			camera: {
				offset: [35, 35, 35],
				viewSpan: state.stageSize * 0.85,
				near: 0.1,
				far: 250,
				minZoom: 48,
				maxZoom: 96,
				shadowExtent: state.stageSize
			}
		};

		const nextStageKey = `${state.stageId}:${nextConfig.visualAssetUrl ?? ''}:${boundsSpan(nextConfig.bounds).maxSpan}`;
		this.activeConfig = nextConfig;
		this.entities = state.entities;
		this.localEntityId = state.localEntityId;
		this.attackTargetId = state.attackTargetId;
		this.recentHits = state.recentHits;
		this.recentAttacks = state.recentAttacks;
		this.apiBaseUrl = state.apiBaseUrl;
		this.interactive = state.interactive;

		if (nextStageKey !== this.stageKey) {
			this.stageKey = nextStageKey;
			this.focusInitialized = false;
			this.perfMonitor.reset();
			this.applyStageConfig(nextConfig);
		} else {
			this.updateComposer();
		}

		if (this.localEntityId !== this.trackedLocalEntityId) {
			this.trackedLocalEntityId = this.localEntityId;
			this.approach.cancel();
		}

		const localEntity = this.entities.find((e) => e.id === this.localEntityId);
		this.hasLocalPlayer = Boolean(localEntity);
		if (localEntity) {
			this.targetFocus.set(
				localEntity.position.x,
				localEntity.position.y + 1,
				localEntity.position.z
			);
			this.perfMonitor.checkPlayerMoved(localEntity.position);
		} else {
			const c = boundsCenter(nextConfig.bounds);
			this.targetFocus.set(c.x, 0, c.z);
		}

		// Evaluate pending approach
		const cmd = this.approach.evaluate(
			localEntity,
			this.entities,
			this.interactive,
			this.activeConfig.bounds
		);
		this.pendingTargetId = this.approach.targetId;
		if (cmd.type === 'interact') {
			this.onInteract?.(cmd.action, cmd.targetId);
		} else if (cmd.type === 'move') {
			this.onMove?.(cmd.x, cmd.z);
		}

		// Clear stale hover
		if (this.hoveredInteractable) {
			if (!this.interactive) {
				this.setHovered(null);
			} else {
				const tgt = this.entities.find((e) => e.id === this.hoveredInteractable!.id);
				if (!tgt || !tgt.interactable || (tgt.health && tgt.health.current <= 0)) {
					this.setHovered(null);
				}
			}
		}

		// Compute in-range & nearest interactable once per snapshot
		const inRangeSet = new Set<string>();
		let bestId = '';
		let bestDist = Infinity;
		if (localEntity) {
			for (const e of this.entities) {
				if (!e.interactable) continue;
				if (e.health && e.health.current <= 0) continue;
				if (Math.abs(localEntity.position.y - e.position.y) > MAX_INTERACT_ELEVATION_DELTA) {
					continue;
				}
				const d = distanceXZ(localEntity.position, e.position);
				if (d <= e.interactable.range) {
					inRangeSet.add(e.id);
					if (e.id !== this.attackTargetId && d < bestDist) {
						bestDist = d;
						bestId = e.id;
					}
				}
			}
		}
		this.nearestInteractableId = bestId;

		// Reconcile EntityViews imperatively
		const aliveIds = new Set<string>();
		const colliders: THREE.Object3D[] = [];
		for (const entity of this.entities) {
			aliveIds.add(entity.id);
			const syncState = {
				entity,
				isLocalPlayer: entity.id === this.localEntityId,
				inRange: inRangeSet.has(entity.id),
				isPrimaryTarget: entity.id === bestId,
				isPendingTarget: entity.id === this.pendingTargetId,
				isAttackTarget: entity.id === this.attackTargetId,
				hovered: this.hoveredInteractable?.id === entity.id,
				interactive: this.interactive,
				lastHit: this.recentHits[entity.id],
				lastAttack: this.recentAttacks[entity.id],
				apiBaseUrl: this.apiBaseUrl,
				hideAuthoredShells: this.activeConfig.hideAuthoredShells,
				shadowsEnabled: this.preset.shadowsEnabled
			};

			let view = this.entityViews.get(entity.id);
			if (!view) {
				view = new EntityView(syncState);
				this.entityViews.set(entity.id, view);
				this.entitiesGroup.add(view.group);
			} else {
				view.sync(syncState);
			}
			if (view.colliderMesh) {
				colliders.push(view.colliderMesh);
			}
		}

		for (const [id, view] of this.entityViews.entries()) {
			if (!aliveIds.has(id)) {
				this.entitiesGroup.remove(view.group);
				view.dispose();
				this.entityViews.delete(id);
			}
		}
		this.interactableColliders = colliders;
	}

	private applyGraphicsPreset(): void {
		const dpr = Math.min(window.devicePixelRatio || 1, this.preset.maxDpr);
		this.renderer.setPixelRatio(dpr);
		this.renderer.setSize(this.width, this.height, false);
		this.renderer.shadowMap.enabled = this.preset.shadowsEnabled;

		this.dirLight.castShadow = this.preset.shadowsEnabled;
		const mapSize = this.preset.shadowMapSize;
		if (this.dirLight.shadow.mapSize.x !== mapSize) {
			this.dirLight.shadow.mapSize.set(mapSize, mapSize);
			if (this.dirLight.shadow.map) {
				this.dirLight.shadow.map.dispose();
				this.dirLight.shadow.map = null;
			}
		}
		this.updateShadowFrustumExtent();

		if (this.authoredRoot) {
			applyStageShadowPolicy(
				this.authoredRoot,
				this.preset.shadowsEnabled,
				this.preset.shadowCastEnvironmentProps
			);
		}
		if (this.legacyGroup) {
			this.legacyGroup.traverse((obj) => {
				if (obj instanceof THREE.Mesh && obj.name === 'legacy-ground') {
					obj.receiveShadow = this.preset.shadowsEnabled;
				}
			});
		}
		for (const view of this.entityViews.values()) {
			view.setShadowsEnabled(this.preset.shadowsEnabled);
		}

		this.updateComposer();
	}

	private updateShadowFrustumExtent(): void {
		const ext = this.preset.shadowExtent;
		const sc = this.dirLight.shadow.camera;
		sc.left = -ext;
		sc.right = ext;
		sc.top = ext;
		sc.bottom = -ext;
		sc.near = 1;
		sc.far = 220;
		sc.updateProjectionMatrix();
	}

	private computeDefaultZoom(cfg: StagePresentationConfig): number {
		const rawZoom = Math.min(this.width, this.height) / cfg.camera.viewSpan;
		return Math.min(cfg.camera.maxZoom, Math.max(cfg.camera.minZoom, rawZoom));
	}

	private applyStageConfig(cfg: StagePresentationConfig): void {
		this.scene.background = new THREE.Color(cfg.backgroundColor);
		const fog = cfg.atmosphere?.fog;
		this.scene.fog = fog ? new THREE.Fog(fog.color, fog.near, fog.far) : null;
		this.renderer.toneMappingExposure = cfg.atmosphere?.toneMappingExposure ?? 1.0;

		this.camera.near = cfg.camera.near;
		this.camera.far = cfg.camera.far;
		this.camera.zoom = this.computeDefaultZoom(cfg);
		this.camera.updateProjectionMatrix();
		this.controls.minZoom = cfg.camera.minZoom;
		this.controls.maxZoom = cfg.camera.maxZoom;
		this.basePolarAngle = computeCameraBasePolar(cfg.camera.offset);
		this.currentPolarAngle = computeZoomCurvePolar(
			this.basePolarAngle,
			this.camera.zoom,
			cfg.camera.minZoom,
			cfg.camera.maxZoom
		);
		this.controls.minPolarAngle = this.currentPolarAngle;
		this.controls.maxPolarAngle = this.currentPolarAngle;

		const lighting = cfg.lighting;
		this.hemiLight.color.set(lighting?.hemisphereSky ?? '#f8fafc');
		this.hemiLight.groundColor.set(lighting?.hemisphereGround ?? '#4d7c0f');
		this.hemiLight.intensity = lighting?.hemisphereIntensity ?? 0.9;
		this.dirLight.color.set(lighting?.directionalColor ?? '#ffffff');
		this.dirLight.intensity = lighting?.directionalIntensity ?? 1.15;
		this.dirLight.shadow.bias = cfg.visualAssetUrl ? -0.0005 : 0;
		this.updateShadowFrustumExtent();

		for (const pl of this.pointLights) {
			this.scene.remove(pl);
		}
		this.pointLights = [];
		for (const l of lighting?.pointLights ?? []) {
			const pl = new THREE.PointLight(l.color, l.intensity, l.distance ?? 16, l.decay ?? 1.5);
			pl.position.set(l.position[0], l.position[1], l.position[2]);
			this.scene.add(pl);
			this.pointLights.push(pl);
		}

		// Sky PMREM IBL
		const envIntensity = cfg.atmosphere?.environmentIntensity ?? 0;
		const skyCol = lighting?.hemisphereSky ?? '#cbe6ff';
		const horizonCol = fog?.color ?? cfg.backgroundColor;
		const groundCol = lighting?.hemisphereGround ?? '#4d7c0f';
		const nextEnvKey = `${envIntensity}|${skyCol}|${horizonCol}|${groundCol}`;
		if (nextEnvKey !== this.envKey) {
			this.envKey = nextEnvKey;
			this.disposeEnv();
			if (envIntensity > 0) {
				this.envHandle = createSkyEnvironmentTexture(this.renderer, skyCol, horizonCol, groundCol);
				this.scene.environment = this.envHandle.texture;
				this.scene.environmentIntensity = envIntensity;
			} else {
				this.scene.environment = null;
				this.scene.environmentIntensity = 0;
			}
		}

		this.updateComposer();
		this.clearStageMeshes();

		const seq = ++this.stageLoadSeq;
		if (cfg.visualAssetUrl) {
			void loadStageVisualAsset(cfg.visualAssetUrl)
				.then((asset) => {
					if (this.disposed || seq !== this.stageLoadSeq) return;
					this.waterMaterials = upgradeCoastalWaterMaterials(asset.scene, cfg.atmosphere?.fog);
					applyStageShadowPolicy(
						asset.scene,
						this.preset.shadowsEnabled,
						this.preset.shadowCastEnvironmentProps
					);
					installCameraOcclusion(asset.scene, this.occlusionUniforms);
					this.authoredRoot = asset.scene;
					this.walkableTargets = collectWalkableTargets(asset.scene);
					this.stageGroup.add(asset.scene);
				})
				.catch(() => {
					// Stage error logging is handled by WorldController on StageLoad.
				});
		} else {
			const c = boundsCenter(cfg.bounds);
			const s = boundsSpan(cfg.bounds);
			const lg = new THREE.Group();
			const ground = new THREE.Mesh(
				new THREE.PlaneGeometry(s.width, s.depth),
				new THREE.MeshStandardMaterial({ color: '#86efac', roughness: 0.95 })
			);
			ground.name = 'legacy-ground';
			ground.position.set(c.x, 0, c.z);
			ground.rotation.x = -Math.PI / 2;
			ground.receiveShadow = this.preset.shadowsEnabled;
			const grid = new THREE.GridHelper(
				s.maxSpan,
				Math.max(1, Math.round(s.maxSpan / 2)),
				'#15803d',
				'#4ade80'
			);
			grid.position.set(c.x, 0.01, c.z);
			grid.raycast = noopRaycast;
			lg.add(ground, grid);
			this.legacyGroup = lg;
			this.walkableTargets = [ground];
			this.stageGroup.add(lg);
		}
	}

	private clearStageMeshes(): void {
		if (this.authoredRoot) {
			this.stageGroup.remove(this.authoredRoot);
			this.authoredRoot = null;
		}
		if (this.legacyGroup) {
			this.legacyGroup.traverse((obj) => {
				if (obj instanceof THREE.Mesh || obj instanceof THREE.LineSegments) {
					obj.geometry?.dispose();
					if (Array.isArray(obj.material)) {
						for (const m of obj.material) m.dispose();
					} else {
						obj.material?.dispose();
					}
				}
			});
			this.stageGroup.remove(this.legacyGroup);
			this.legacyGroup = null;
		}
		this.walkableTargets = [];
		this.waterMaterials = [];
	}

	private updateComposer(): void {
		const bloomCfg = this.activeConfig.atmosphere?.bloom;
		const wantsBloom = Boolean(this.preset.bloomEnabled && bloomCfg?.enabled);
		if (!wantsBloom) {
			this.disposeComposer();
			return;
		}

		const pr = Math.min(window.devicePixelRatio || 1, this.preset.maxDpr);
		if (!this.composer) {
			this.composerRT = new THREE.WebGLRenderTarget(
				Math.max(1, Math.floor(this.width * pr)),
				Math.max(1, Math.floor(this.height * pr)),
				{ type: THREE.HalfFloatType, samples: 0 }
			);
			this.composer = new EffectComposer(this.renderer, this.composerRT);
			this.composer.setPixelRatio(pr);
			this.composer.setSize(this.width, this.height);

			this.renderPass = new RenderPass(this.scene, this.camera);
			this.bloomPass = new UnrealBloomPass(
				new THREE.Vector2(this.width, this.height),
				bloomCfg!.strength,
				bloomCfg!.radius,
				bloomCfg!.threshold
			);
			this.composer.addPass(this.renderPass);
			this.composer.addPass(this.bloomPass);
			this.composer.addPass(new OutputPass());
		} else {
			this.composer.setPixelRatio(pr);
			this.composer.setSize(this.width, this.height);
			if (this.bloomPass && bloomCfg) {
				this.bloomPass.strength = bloomCfg.strength;
				this.bloomPass.radius = bloomCfg.radius;
				this.bloomPass.threshold = bloomCfg.threshold;
				this.bloomPass.setSize(this.width, this.height);
			}
		}
	}

	private disposeComposer(): void {
		if (this.composer) {
			this.composer.dispose();
			this.composer = null;
		}
		if (this.composerRT) {
			this.composerRT.dispose();
			this.composerRT = null;
		}
		this.renderPass = null;
		this.bloomPass = null;
	}

	private disposeEnv(): void {
		if (this.envHandle) {
			if (this.scene.environment === this.envHandle.texture) {
				this.scene.environment = null;
			}
			this.envHandle.dispose();
			this.envHandle = null;
		}
	}

	private handleResize(): void {
		if (this.disposed) return;
		this.width = Math.max(1, this.container.clientWidth || 1);
		this.height = Math.max(1, this.container.clientHeight || 1);

		const halfW = this.width * 0.5;
		const halfH = this.height * 0.5;
		this.camera.left = -halfW;
		this.camera.right = halfW;
		this.camera.top = halfH;
		this.camera.bottom = -halfH;
		this.camera.zoom = this.computeDefaultZoom(this.activeConfig);
		this.camera.updateProjectionMatrix();

		const pr = Math.min(window.devicePixelRatio || 1, this.preset.maxDpr);
		this.renderer.setPixelRatio(pr);
		this.renderer.setSize(this.width, this.height, false);
		if (this.composer) {
			this.composer.setPixelRatio(pr);
			this.composer.setSize(this.width, this.height);
			this.bloomPass?.setSize(this.width, this.height);
		}
	}

	private updatePointerNdc(event: PointerEvent): boolean {
		const rect = this.renderer.domElement.getBoundingClientRect();
		if (rect.width <= 0 || rect.height <= 0) return false;
		this.pointerNdc.x = ((event.clientX - rect.left) / rect.width) * 2 - 1;
		this.pointerNdc.y = -((event.clientY - rect.top) / rect.height) * 2 + 1;
		return true;
	}

	private setHovered(next: HoveredInteractable | null): void {
		if (next === this.hoveredInteractable) return;
		const prevId = this.hoveredInteractable?.id;
		this.hoveredInteractable = next;
		this.onHoverInteractable?.(next);

		if (prevId) {
			const prevView = this.entityViews.get(prevId);
			if (prevView) {
				this.syncSingleView(prevView);
			}
		}
		if (next?.id && next.id !== prevId) {
			const nextView = this.entityViews.get(next.id);
			if (nextView) {
				this.syncSingleView(nextView);
			}
		}
	}

	private syncSingleView(view: EntityView): void {
		const localEntity = this.entities.find((e) => e.id === this.localEntityId);
		const inRange =
			Boolean(localEntity && view.entity.interactable) &&
			(!view.entity.health || view.entity.health.current > 0) &&
			Math.abs(localEntity!.position.y - view.entity.position.y) <= MAX_INTERACT_ELEVATION_DELTA &&
			distanceXZ(localEntity!.position, view.entity.position) <= view.entity.interactable!.range;

		view.sync({
			entity: view.entity,
			isLocalPlayer: view.entity.id === this.localEntityId,
			inRange,
			isPrimaryTarget: view.entity.id === this.nearestInteractableId,
			isPendingTarget: view.entity.id === this.pendingTargetId,
			isAttackTarget: view.entity.id === this.attackTargetId,
			hovered: this.hoveredInteractable?.id === view.entity.id,
			interactive: this.interactive,
			lastHit: this.recentHits[view.entity.id],
			lastAttack: this.recentAttacks[view.entity.id],
			apiBaseUrl: this.apiBaseUrl,
			hideAuthoredShells: this.activeConfig.hideAuthoredShells,
			shadowsEnabled: this.preset.shadowsEnabled
		});
	}

	private pickInteractableEntity(): EntitySnapshot | null {
		if (!this.interactive || this.interactableColliders.length === 0) return null;
		this.raycaster.setFromCamera(this.pointerNdc, this.camera);
		const hits = this.raycaster.intersectObjects(this.interactableColliders, false);
		if (hits.length === 0) return null;
		const id = hits[0].object.userData.entityId as string | undefined;
		if (!id) return null;
		return this.entities.find((e) => e.id === id) ?? null;
	}

	private readonly handlePointerMove = (event: PointerEvent): void => {
		if (!this.interactive) {
			if (this.hoveredInteractable) this.setHovered(null);
			return;
		}
		if (!this.updatePointerNdc(event)) return;

		// Hover raycast tests ONLY the ~15 tiny interactable colliders (never terrain/stairs).
		const hit = this.pickInteractableEntity();
		if (hit?.interactable) {
			const next = updateHoveredInteractable(
				this.hoveredInteractable,
				hit.id,
				hit.interactable.action,
				true
			);
			this.setHovered(next);
		} else if (this.hoveredInteractable) {
			this.setHovered(null);
		}
	};

	private readonly handlePointerDown = (event: PointerEvent): void => {
		if (event.button === 0) {
			this.pointerDownPos = { x: event.clientX, y: event.clientY, button: event.button };
		}
	};

	private readonly handlePointerUp = (event: PointerEvent): void => {
		const down = this.pointerDownPos;
		this.pointerDownPos = null;
		if (!this.interactive || !down || down.button !== 0 || event.button !== 0) return;
		if (Math.hypot(event.clientX - down.x, event.clientY - down.y) > CLICK_DRAG_THRESHOLD_PX) {
			return;
		}
		if (!this.updatePointerNdc(event)) return;

		// 1. Check interactable entity colliders first.
		const target = this.pickInteractableEntity();
		if (target) {
			this.handleEntityInteract(target);
			return;
		}

		// 2. Raycast walkable terrain/stairs strictly ONCE on left-click.
		if (!this.onMove || this.walkableTargets.length === 0) return;
		this.raycaster.setFromCamera(this.pointerNdc, this.camera);
		const hits = this.raycaster.intersectObjects(this.walkableTargets, false);
		for (const hit of hits) {
			if (
				!this.activeConfig.visualAssetUrl ||
				isWalkableVisualClickHit({ object: hit.object, face: hit.face })
			) {
				this.dispatchGroundMove(hit.point.x, hit.point.y, hit.point.z);
				return;
			}
		}
	};

	private readonly handlePointerLeave = (): void => {
		this.pointerDownPos = null;
		if (this.hoveredInteractable) {
			this.setHovered(null);
		}
	};

	private readonly handleKeyDown = (event: KeyboardEvent): void => {
		if (!this.interactive) return;
		const active = document.activeElement;
		if (
			active instanceof HTMLInputElement ||
			active instanceof HTMLTextAreaElement ||
			(active instanceof HTMLElement && active.isContentEditable)
		) {
			return;
		}
		if (event.key === 'Escape' && this.pendingTargetId) {
			this.approach.cancel();
			this.pendingTargetId = '';
			return;
		}
		if (!this.onInteract || !this.nearestInteractableId) return;
		if (event.key !== 'e' && event.key !== 'E') return;
		const target = this.entities.find((e) => e.id === this.nearestInteractableId);
		if (!target?.interactable) return;
		event.preventDefault();
		this.approach.cancel();
		this.pendingTargetId = '';
		this.onInteract(target.interactable.action, target.id);
	};

	private showMoveMarker(x: number, y: number, z: number): void {
		this.moveMarker.position.set(x, y + 0.06, z);
		this.moveMarker.visible = true;
		this.markerHideAt = performance.now() + 900;
	}

	private dispatchGroundMove(px: number, py: number, pz: number): void {
		if (!this.interactive || !this.onMove) return;
		this.approach.cancel();
		this.pendingTargetId = '';
		const x = Number(px.toFixed(2));
		const y = Number(py.toFixed(2));
		const z = Number(pz.toFixed(2));
		const localEntity = this.entities.find((e) => e.id === this.localEntityId);
		this.perfMonitor.markMoveClick(localEntity ? localEntity.position : null);
		this.showMoveMarker(x, y, z);
		this.onMove(x, z, y);
	}

	private handleEntityInteract(target: EntitySnapshot): void {
		if (!this.interactive) return;
		const resolution = resolveEntityLeftClick(getEntityActions(target));
		if (resolution.mode !== 'execute') return;
		if (target.id === this.attackTargetId && resolution.option.action === 'target.attack') return;

		const localEntity = this.entities.find((e) => e.id === this.localEntityId);
		const cmd = this.approach.startOrInteract(localEntity, target, this.activeConfig.bounds);
		this.pendingTargetId = this.approach.targetId;
		if (cmd.type === 'interact') {
			this.onInteract?.(cmd.action, cmd.targetId);
		} else if (cmd.type === 'move') {
			this.perfMonitor.markMoveClick(localEntity ? localEntity.position : null);
			this.showMoveMarker(cmd.x, target.position.y, cmd.z);
			this.onMove?.(cmd.x, cmd.z, Number(target.position.y.toFixed(2)));
		}
	}

	private readonly loop = (): void => {
		if (this.disposed) return;
		this.rafId = requestAnimationFrame(this.loop);

		const now = performance.now();
		const frameMs = Math.max(0.1, now - this.lastFrameTime);
		const delta = Math.min(0.05, frameMs * 0.001);
		this.lastFrameTime = now;

		// Camera follow preserving horizontal orbit angle while curving polar pitch with zoom
		const camOffset = this.activeConfig.camera.offset;
		const minZoom = this.activeConfig.camera.minZoom;
		const maxZoom = this.activeConfig.camera.maxZoom;
		const targetPolar = computeZoomCurvePolar(
			this.basePolarAngle,
			this.camera.zoom,
			minZoom,
			maxZoom
		);
		const focusLift = this.hasLocalPlayer
			? computeZoomFocusLift(this.camera.zoom, minZoom, maxZoom)
			: 0;
		if (!this.focusInitialized) {
			this.currentFocus.copy(this.targetFocus);
			this.currentPolarAngle = targetPolar;
			this.cameraTarget.set(
				this.currentFocus.x,
				this.currentFocus.y + focusLift,
				this.currentFocus.z
			);
			this.camera.position.set(
				this.cameraTarget.x + camOffset[0],
				this.cameraTarget.y + camOffset[1],
				this.cameraTarget.z + camOffset[2]
			);
			this.controls.target.copy(this.cameraTarget);
			this.controls.minPolarAngle = this.currentPolarAngle;
			this.controls.maxPolarAngle = this.currentPolarAngle;
			this.controls.update();
			this.focusInitialized = true;
		} else {
			const alpha = 1 - Math.exp(-10 * delta);
			const polarAlpha = 1 - Math.exp(-12 * delta);
			this.currentPolarAngle += (targetPolar - this.currentPolarAngle) * polarAlpha;
			this.focusDelta.copy(this.currentFocus);
			this.currentFocus.lerp(this.targetFocus, alpha);
			this.focusDelta.subVectors(this.currentFocus, this.focusDelta);
			this.camera.position.add(this.focusDelta);
			this.cameraTarget.set(
				this.currentFocus.x,
				this.currentFocus.y + focusLift,
				this.currentFocus.z
			);
			this.controls.target.copy(this.cameraTarget);
			this.controls.minPolarAngle = this.currentPolarAngle;
			this.controls.maxPolarAngle = this.currentPolarAngle;
			this.controls.update();
		}

		// Texel-snapped camera-following directional shadow frustum
		const dirOffset = this.activeConfig.lighting?.directionalOffset ?? [20, 45, 15];
		if (this.preset.shadowsEnabled) {
			const texelWorld = (this.preset.shadowExtent * 2) / Math.max(1, this.preset.shadowMapSize);
			this.snappedFocus.set(
				Math.round(this.currentFocus.x / texelWorld) * texelWorld,
				Math.round(this.currentFocus.y / texelWorld) * texelWorld,
				Math.round(this.currentFocus.z / texelWorld) * texelWorld
			);
			this.dirLightTarget.position.copy(this.snappedFocus);
			this.dirLight.position.set(
				this.snappedFocus.x + dirOffset[0],
				this.snappedFocus.y + dirOffset[1],
				this.snappedFocus.z + dirOffset[2]
			);
		} else {
			const c = boundsCenter(this.activeConfig.bounds);
			this.dirLightTarget.position.set(c.x, 0, c.z);
			this.dirLight.position.set(c.x + dirOffset[0], dirOffset[1], c.z + dirOffset[2]);
		}

		// Water animation
		for (const mat of this.waterMaterials) {
			mat.uniforms.uTime.value += delta;
		}

		// Update all EntityViews
		let activeAnimators = 0;
		let totalCharacters = 0;
		for (const view of this.entityViews.values()) {
			if (view.hasCharacterModel) totalCharacters++;
			if (view.update(delta)) {
				activeAnimators++;
			}
		}

		if (this.moveMarker.visible && now > this.markerHideAt) {
			this.moveMarker.visible = false;
		}

		// Update GPU camera-to-player ghost-mode occlusion uniforms
		if (this.hasLocalPlayer) {
			const localView = this.entityViews.get(this.localEntityId);
			const feetPos = localView
				? localView.group.position
				: this.occlusionFallbackFeet.set(
						this.currentFocus.x,
						this.currentFocus.y - 1,
						this.currentFocus.z
					);
			const zoomProgress = computeZoomProgress(this.camera.zoom, minZoom, maxZoom);
			updateCameraOcclusionUniforms(this.occlusionUniforms, feetPos, this.camera.position, zoomProgress);
		} else {
			disableCameraOcclusion(this.occlusionUniforms);
		}

		// Render (direct WebGL by default; optional EffectComposer on High preset)
		if (this.composer && this.renderPass) {
			this.renderPass.camera = this.camera;
			this.composer.render();
		} else {
			this.renderer.render(this.scene, this.camera);
		}

		this.perfMonitor.recordFrame(
			{
				frameMs,
				drawCalls: this.renderer.info.render.calls,
				triangles: this.renderer.info.render.triangles,
				activeAnimators,
				totalCharacters,
				nowMs: now
			},
			this.onPerfStats
		);
	};

	dispose(): void {
		if (this.disposed) return;
		this.disposed = true;
		this.stageLoadSeq++;

		if (this.rafId !== null) {
			cancelAnimationFrame(this.rafId);
			this.rafId = null;
		}
		this.resizeObserver.disconnect();
		this.renderer.domElement.removeEventListener('pointermove', this.handlePointerMove);
		this.renderer.domElement.removeEventListener('pointerdown', this.handlePointerDown);
		this.renderer.domElement.removeEventListener('pointerup', this.handlePointerUp);
		this.renderer.domElement.removeEventListener('pointerleave', this.handlePointerLeave);
		window.removeEventListener('keydown', this.handleKeyDown);

		for (const view of this.entityViews.values()) {
			this.entitiesGroup.remove(view.group);
			view.dispose();
		}
		this.entityViews.clear();
		this.clearStageMeshes();
		this.disposeComposer();
		this.disposeEnv();
		disableCameraOcclusion(this.occlusionUniforms);

		this.moveMarker.geometry.dispose();
		(this.moveMarker.material as THREE.Material).dispose();
		this.controls.dispose();
		this.renderer.dispose();
		this.renderer.domElement.remove();
	}
}
