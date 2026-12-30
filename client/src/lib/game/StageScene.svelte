<script lang="ts">
	import { T, useTask, useThrelte } from '@threlte/core';
	import { interactivity, OrbitControls, type IntersectionEvent } from '@threlte/extras';
	import { onDestroy } from 'svelte';
	import * as THREE from 'three';
	import type { OrbitControls as ThreeOrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
	import { EffectComposer } from 'three/examples/jsm/postprocessing/EffectComposer.js';
	import { OutputPass } from 'three/examples/jsm/postprocessing/OutputPass.js';
	import { RenderPass } from 'three/examples/jsm/postprocessing/RenderPass.js';
	import { UnrealBloomPass } from 'three/examples/jsm/postprocessing/UnrealBloomPass.js';
	import AuthoredStageEnvironment from './AuthoredStageEnvironment.svelte';
	import { ApproachController, distanceXZ } from './approach';
	import { createSkyEnvironmentTexture, type SkyEnvironmentHandle } from './stage-postprocessing';
	import {
		getEntityActions,
		resolveEntityLeftClick,
		updateHoveredInteractable,
		type HoveredInteractable
	} from './interaction-ui';
	import {
		boundsCenter,
		boundsSpan,
		stageBoundsFromSize,
		type StagePresentationConfig
	} from './stage-registry';
	import StageEntity from './StageEntity.svelte';
	import type { EntitySnapshot } from './types';

	interface Props {
		entities: EntitySnapshot[];
		localEntityId: string;
		attackTargetId?: string;
		recentHits?: Record<string, { damage: number; seq: number }>;
		recentAttacks?: Record<string, { seq: number }>;
		apiBaseUrl?: string;
		stageSize: number;
		stageId?: string;
		stageConfig?: StagePresentationConfig;
		interactive: boolean;
		onMove?: (x: number, z: number, y?: number) => void;
		onInteract?: (action: string, targetId: string) => void;
		onHoverInteractable?: (hovered: HoveredInteractable | null) => void;
	}

	let {
		entities,
		localEntityId,
		attackTargetId = '',
		recentHits = {},
		recentAttacks = {},
		apiBaseUrl,
		stageSize,
		stageId = '',
		stageConfig,
		interactive,
		onMove,
		onInteract,
		onHoverInteractable
	}: Props = $props();

	interactivity();

	const { scene, size, renderer, camera, autoRender, renderStage } = useThrelte();

	let activeConfig = $derived<StagePresentationConfig>(
		stageConfig ?? {
			id: stageId,
			slug: 'default',
			bounds: stageBoundsFromSize(stageSize),
			visualAssetUrl: undefined,
			hideAuthoredShells: false,
			backgroundColor: '#dbeafe',
			camera: {
				offset: [35, 35, 35],
				viewSpan: stageSize * 0.85,
				near: 0.1,
				far: 250,
				minZoom: 6,
				maxZoom: 45,
				shadowExtent: stageSize
			}
		}
	);

	let center = $derived(boundsCenter(activeConfig.bounds));
	let span = $derived(boundsSpan(activeConfig.bounds));
	let initialZoom = $derived(Math.min($size.width, $size.height) / activeConfig.camera.viewSpan);
	let camOffset = $derived(activeConfig.camera.offset);
	let shadowSize = $derived<[number, number]>(
		activeConfig.visualAssetUrl ? [2048, 2048] : [1024, 1024]
	);
	let lighting = $derived(activeConfig.lighting);
	let atmosphere = $derived(activeConfig.atmosphere);
	let directionalOffset = $derived<[number, number, number]>(
		lighting?.directionalOffset ?? [20, 45, 15]
	);

	let envHandle: SkyEnvironmentHandle | null = null;
	let composer: EffectComposer | null = null;
	let composerRT: THREE.WebGLRenderTarget | null = null;
	let renderPass: RenderPass | null = null;
	let bloomPass: UnrealBloomPass | null = null;
	let bloomActive = $state(false);

	function disposeEnv() {
		if (envHandle) {
			if (scene.environment === envHandle.texture) {
				scene.environment = null;
			}
			envHandle.dispose();
			envHandle = null;
		}
	}

	function disposeComposer() {
		if (composer) {
			composer.dispose();
			composer = null;
		}
		if (composerRT) {
			composerRT.dispose();
			composerRT = null;
		}
		renderPass = null;
		bloomPass = null;
		bloomActive = false;
		autoRender.set(true);
	}

	$effect(() => {
		scene.background = new THREE.Color(activeConfig.backgroundColor);
	});

	$effect(() => {
		renderer.outputColorSpace = THREE.SRGBColorSpace;
		renderer.toneMapping = THREE.ACESFilmicToneMapping;
		renderer.toneMappingExposure = atmosphere?.toneMappingExposure ?? 1.0;
	});

	$effect(() => {
		const fogCfg = atmosphere?.fog;
		scene.fog = fogCfg ? new THREE.Fog(fogCfg.color, fogCfg.near, fogCfg.far) : null;
	});

	$effect(() => {
		const envIntensity = atmosphere?.environmentIntensity ?? 0;
		const skyCol = lighting?.hemisphereSky ?? '#cbe6ff';
		const horizonCol = atmosphere?.fog?.color ?? activeConfig.backgroundColor;
		const groundCol = lighting?.hemisphereGround ?? '#4d7c0f';

		disposeEnv();
		if (envIntensity > 0 && renderer.getContext()) {
			envHandle = createSkyEnvironmentTexture(renderer, skyCol, horizonCol, groundCol);
			scene.environment = envHandle.texture;
			scene.environmentIntensity = envIntensity;
		} else {
			scene.environment = null;
			scene.environmentIntensity = 0;
		}

		return () => {
			disposeEnv();
		};
	});

	$effect(() => {
		const bloomCfg = atmosphere?.bloom;
		if (!bloomCfg?.enabled || !renderer.getContext()) {
			disposeComposer();
			return;
		}

		const w = Math.max(1, $size.width);
		const h = Math.max(1, $size.height);
		const pr = renderer.getPixelRatio();

		if (!composer) {
			composerRT = new THREE.WebGLRenderTarget(Math.floor(w * pr), Math.floor(h * pr), {
				type: THREE.HalfFloatType,
				samples: 4
			});
			composer = new EffectComposer(renderer, composerRT);
			composer.setPixelRatio(pr);
			composer.setSize(w, h);

			renderPass = new RenderPass(scene, camera.current);
			bloomPass = new UnrealBloomPass(
				new THREE.Vector2(w, h),
				bloomCfg.strength,
				bloomCfg.radius,
				bloomCfg.threshold
			);
			const outputPass = new OutputPass();

			composer.addPass(renderPass);
			composer.addPass(bloomPass);
			composer.addPass(outputPass);
			bloomActive = true;
			autoRender.set(false);
		} else {
			composer.setPixelRatio(pr);
			composer.setSize(w, h);
			if (bloomPass) {
				bloomPass.strength = bloomCfg.strength;
				bloomPass.radius = bloomCfg.radius;
				bloomPass.threshold = bloomCfg.threshold;
				bloomPass.setSize(w, h);
			}
		}
	});

	useTask(
		() => {
			if (!bloomActive || !composer || !renderPass) return;
			renderPass.camera = camera.current;
			composer.render();
		},
		{ stage: renderStage, autoInvalidate: false }
	);

	onDestroy(() => {
		disposeComposer();
		disposeEnv();
		scene.fog = null;
	});

	let cameraRef: THREE.OrthographicCamera | undefined = $state();
	let controlsRef: ThreeOrbitControls | undefined = $state();

	const targetFocus = new THREE.Vector3();
	const currentFocus = new THREE.Vector3();
	const focusDelta = new THREE.Vector3();
	let focusInitialized = false;
	let trackedStageKey = '';

	$effect(() => {
		const stageKey = `${stageId}:${activeConfig.visualAssetUrl ?? ''}`;
		if (stageKey !== trackedStageKey) {
			trackedStageKey = stageKey;
			focusInitialized = false;
		}
	});

	let localEntity = $derived(entities.find((e) => e.id === localEntityId));

	$effect(() => {
		if (localEntity) {
			targetFocus.set(localEntity.position.x, localEntity.position.y + 1, localEntity.position.z);
		} else {
			targetFocus.set(center.x, 0, center.z);
		}
	});

	const MAX_INTERACT_ELEVATION_DELTA = 2.0;

	let inRangeIds = $derived.by(() => {
		const set: Record<string, boolean> = {};
		if (!localEntity) return set;
		for (const e of entities) {
			if (!e.interactable) continue;
			if (e.health && e.health.current <= 0) continue;
			if (Math.abs(localEntity.position.y - e.position.y) > MAX_INTERACT_ELEVATION_DELTA) continue;
			if (distanceXZ(localEntity.position, e.position) <= e.interactable.range) {
				set[e.id] = true;
			}
		}
		return set;
	});

	let nearestInteractableId = $derived.by(() => {
		if (!localEntity) return '';
		let bestId = '';
		let bestDist = Infinity;
		for (const e of entities) {
			if (!e.interactable) continue;
			if (e.id === attackTargetId) continue;
			if (e.health && e.health.current <= 0) continue;
			if (Math.abs(localEntity.position.y - e.position.y) > MAX_INTERACT_ELEVATION_DELTA) continue;
			const d = distanceXZ(localEntity.position, e.position);
			if (d <= e.interactable.range && d < bestDist) {
				bestDist = d;
				bestId = e.id;
			}
		}
		return bestId;
	});

	const approach = new ApproachController();
	let pendingTargetId = $state('');
	let trackedLocalEntityId = '';
	let hoveredInteractable: HoveredInteractable | null = null;

	function syncPendingTarget() {
		pendingTargetId = approach.targetId;
	}

	function handleEntityHover(entity: EntitySnapshot, hovering: boolean) {
		const action = entity.interactable?.action ?? '';
		const next = updateHoveredInteractable(hoveredInteractable, entity.id, action, hovering);
		if (next !== hoveredInteractable) {
			hoveredInteractable = next;
			onHoverInteractable?.(next);
		}
	}

	$effect(() => {
		if (!hoveredInteractable) return;
		if (!interactive) {
			hoveredInteractable = null;
			onHoverInteractable?.(null);
			return;
		}
		const target = entities.find((e) => e.id === hoveredInteractable!.id);
		if (!target || !target.interactable || (target.health && target.health.current <= 0)) {
			hoveredInteractable = null;
			onHoverInteractable?.(null);
		}
	});

	$effect(() => {
		if (localEntityId !== trackedLocalEntityId) {
			trackedLocalEntityId = localEntityId;
			approach.cancel();
		}
		const cmd = approach.evaluate(localEntity, entities, interactive, activeConfig.bounds);
		syncPendingTarget();
		if (cmd.type === 'interact') {
			onInteract?.(cmd.action, cmd.targetId);
		} else if (cmd.type === 'move') {
			onMove?.(cmd.x, cmd.z);
		}
	});

	let markerPos = $state<[number, number, number]>([0, 0.06, 0]);
	let markerVisible = $state(false);
	let markerHideAt = 0;

	useTask((delta) => {
		if (controlsRef && cameraRef) {
			if (!focusInitialized) {
				currentFocus.copy(targetFocus);
				cameraRef.position.set(
					currentFocus.x + camOffset[0],
					currentFocus.y + camOffset[1],
					currentFocus.z + camOffset[2]
				);
				controlsRef.target.copy(currentFocus);
				controlsRef.update();
				focusInitialized = true;
			} else {
				const alpha = 1 - Math.exp(-10 * delta);
				focusDelta.copy(currentFocus);
				currentFocus.lerp(targetFocus, alpha);
				focusDelta.subVectors(currentFocus, focusDelta);
				// Shift both camera and orbit target by the same delta so user orbit angle is preserved.
				cameraRef.position.add(focusDelta);
				controlsRef.target.copy(currentFocus);
				controlsRef.update();
			}
		}

		if (markerVisible && performance.now() > markerHideAt) {
			markerVisible = false;
		}
	});

	function showMoveMarker(x: number, y: number, z: number) {
		markerPos = [x, y + 0.06, z];
		markerVisible = true;
		markerHideAt = performance.now() + 900;
	}

	function dispatchGroundMove(px: number, py: number, pz: number) {
		if (!interactive || !onMove) return;
		approach.cancel();
		syncPendingTarget();
		const x = Number(px.toFixed(2));
		const y = Number(py.toFixed(2));
		const z = Number(pz.toFixed(2));
		showMoveMarker(x, y, z);
		onMove(x, z, y);
	}

	function handleGroundClick(event: IntersectionEvent<MouseEvent>) {
		if (!interactive || !onMove) return;
		if (event.nativeEvent.button !== 0) return;
		event.stopPropagation();
		dispatchGroundMove(event.point.x, event.point.y, event.point.z);
	}

	function handleEntityInteract(target: EntitySnapshot) {
		if (!interactive) return;
		const resolution = resolveEntityLeftClick(getEntityActions(target));
		if (resolution.mode !== 'execute') return;

		if (target.id === attackTargetId && resolution.option.action === 'target.attack') return;

		const cmd = approach.startOrInteract(localEntity, target, activeConfig.bounds);
		syncPendingTarget();
		if (cmd.type === 'interact') {
			onInteract?.(cmd.action, cmd.targetId);
		} else if (cmd.type === 'move') {
			showMoveMarker(cmd.x, target.position.y, cmd.z);
			onMove?.(cmd.x, cmd.z, Number(target.position.y.toFixed(2)));
		}
	}

	function handleKeyDown(event: KeyboardEvent) {
		if (!interactive) return;
		const active = document.activeElement;
		if (
			active instanceof HTMLInputElement ||
			active instanceof HTMLTextAreaElement ||
			(active instanceof HTMLElement && active.isContentEditable)
		) {
			return;
		}
		if (event.key === 'Escape' && pendingTargetId) {
			approach.cancel();
			syncPendingTarget();
			return;
		}
		if (!onInteract || !nearestInteractableId) return;
		if (event.key !== 'e' && event.key !== 'E') return;
		const target = entities.find((e) => e.id === nearestInteractableId);
		if (!target?.interactable) return;
		event.preventDefault();
		approach.cancel();
		syncPendingTarget();
		onInteract(target.interactable.action, target.id);
	}
</script>

<svelte:window onkeydown={handleKeyDown} />

<T.OrthographicCamera
	bind:ref={cameraRef}
	makeDefault
	position={[center.x + camOffset[0], camOffset[1], center.z + camOffset[2]]}
	zoom={initialZoom}
	near={activeConfig.camera.near}
	far={activeConfig.camera.far}
>
	<OrbitControls
		bind:ref={controlsRef}
		enableDamping
		dampingFactor={0.08}
		enablePan={false}
		minPolarAngle={0.35}
		maxPolarAngle={Math.PI / 2.2}
		minZoom={activeConfig.camera.minZoom}
		maxZoom={activeConfig.camera.maxZoom}
		mouseButtons={{
			LEFT: null,
			MIDDLE: THREE.MOUSE.ROTATE,
			RIGHT: THREE.MOUSE.ROTATE
		}}
	/>
</T.OrthographicCamera>

<T.HemisphereLight
	args={[
		lighting?.hemisphereSky ?? '#f8fafc',
		lighting?.hemisphereGround ?? '#4d7c0f',
		lighting?.hemisphereIntensity ?? 0.9
	]}
/>

<T.DirectionalLight
	position={[
		center.x + directionalOffset[0],
		directionalOffset[1],
		center.z + directionalOffset[2]
	]}
	color={lighting?.directionalColor ?? '#ffffff'}
	intensity={lighting?.directionalIntensity ?? 1.15}
	castShadow
	shadow.mapSize={shadowSize}
	shadow.bias={activeConfig.visualAssetUrl ? -0.0005 : 0}
	shadow.camera.left={-activeConfig.camera.shadowExtent}
	shadow.camera.right={activeConfig.camera.shadowExtent}
	shadow.camera.top={activeConfig.camera.shadowExtent}
	shadow.camera.bottom={-activeConfig.camera.shadowExtent}
/>

{#each lighting?.pointLights ?? [] as light, i (i)}
	<T.PointLight
		position={light.position}
		color={light.color}
		intensity={light.intensity}
		distance={light.distance ?? 16}
		decay={light.decay ?? 1.5}
	/>
{/each}

{#if activeConfig.visualAssetUrl}
	<AuthoredStageEnvironment
		visualAssetUrl={activeConfig.visualAssetUrl}
		{interactive}
		fog={atmosphere?.fog}
		onGroundClick={dispatchGroundMove}
	/>
{:else}
	<!-- Ground plane + grid -->
	<T.Mesh
		position={[center.x, 0, center.z]}
		rotation.x={-Math.PI / 2}
		receiveShadow
		onclick={handleGroundClick}
	>
		<T.PlaneGeometry args={[span.width, span.depth]} />
		<T.MeshStandardMaterial color="#86efac" roughness={0.95} />
	</T.Mesh>

	<T.GridHelper
		args={[span.maxSpan, Math.max(1, Math.round(span.maxSpan / 2)), '#15803d', '#4ade80']}
		position={[center.x, 0.01, center.z]}
	/>
{/if}

{#if markerVisible}
	<T.Mesh position={markerPos} rotation.x={-Math.PI / 2}>
		<T.RingGeometry args={[0.4, 0.65, 24]} />
		<T.MeshBasicMaterial color="#4f46e5" side={THREE.DoubleSide} />
	</T.Mesh>
{/if}

{#each entities as entity (entity.id)}
	<StageEntity
		{entity}
		isLocalPlayer={entity.id === localEntityId}
		inRange={Boolean(inRangeIds[entity.id])}
		isPrimaryTarget={entity.id === nearestInteractableId}
		isPendingTarget={entity.id === pendingTargetId}
		isAttackTarget={entity.id === attackTargetId}
		lastHit={recentHits[entity.id]}
		lastAttack={recentAttacks[entity.id]}
		{apiBaseUrl}
		{interactive}
		hideAuthoredShells={activeConfig.hideAuthoredShells}
		onInteract={() => handleEntityInteract(entity)}
		onHoverChange={(hovering) => handleEntityHover(entity, hovering)}
	/>
{/each}
