<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import * as THREE from 'three';
	import {
		appearanceMeshKey,
		normalizeAppearance,
		type CharacterAppearance
	} from '#lib/game/character-appearance.ts';
	import { CHARACTER_ANIMATIONS_ASSET } from '#lib/game/character-registry.ts';
	import {
		applyAppearanceColors,
		disposeModularCharacterMaterials,
		instantiateModularCharacter,
		loadCharacterAnimations
	} from '#lib/game/character-visual-loader.ts';
	import { resolveVisualAssetUrl } from '#lib/game/stage-registry.ts';

	interface Props {
		appearance: Partial<CharacterAppearance> | null | undefined;
		apiBaseUrl?: string;
		class?: string;
	}

	let { appearance, apiBaseUrl, class: className = 'h-80 w-full' }: Props = $props();

	let container: HTMLDivElement | undefined = $state();
	let canvasEl: HTMLCanvasElement | undefined = $state();
	let renderer: THREE.WebGLRenderer | null = null;
	let scene: THREE.Scene | null = null;
	let camera: THREE.PerspectiveCamera | null = null;
	let turntable: THREE.Group | null = null;
	let resizeObserver: ResizeObserver | null = null;

	let activeRoot: THREE.Group | null = null;
	let mixer: THREE.AnimationMixer | null = null;
	let loadedMeshKey = '';
	let loadSeq = 0;
	let activeAppearance: CharacterAppearance = normalizeAppearance(null);

	let rafId: number | null = null;
	let lastTime = 0;
	let yaw = 0.28;
	let yawVel = 0;
	let dragging = false;
	let lastPointerX = 0;
	let disposed = false;

	function clearModel() {
		if (mixer && activeRoot) {
			mixer.stopAllAction();
			mixer.uncacheRoot(activeRoot);
		}
		mixer = null;
		if (activeRoot && turntable) {
			disposeModularCharacterMaterials(activeRoot);
			turntable.remove(activeRoot);
		}
		activeRoot = null;
	}

	function syncModel(nextRaw: Partial<CharacterAppearance> | null | undefined, apiUrl?: string) {
		const norm = normalizeAppearance(nextRaw);
		activeAppearance = norm;
		const meshKey = `${appearanceMeshKey(norm)}|${apiUrl ?? ''}`;
		if (meshKey === loadedMeshKey) {
			if (activeRoot) {
				applyAppearanceColors(activeRoot, norm);
			}
			return;
		}
		loadedMeshKey = meshKey;
		const seq = ++loadSeq;
		const animUrl =
			resolveVisualAssetUrl(CHARACTER_ANIMATIONS_ASSET, apiUrl) ?? CHARACTER_ANIMATIONS_ASSET;

		Promise.all([instantiateModularCharacter(norm, apiUrl), loadCharacterAnimations(animUrl)])
			.then(([instance, clips]) => {
				if (disposed || seq !== loadSeq || !turntable) {
					disposeModularCharacterMaterials(instance);
					return;
				}
				clearModel();
				applyAppearanceColors(instance, activeAppearance);
				turntable.add(instance);
				activeRoot = instance;

				mixer = new THREE.AnimationMixer(instance);
				const idle = clips.get('Idle_Loop') ?? clips.values().next().value;
				if (idle) {
					const action = mixer.clipAction(idle);
					action.setLoop(THREE.LoopRepeat, Infinity);
					action.play();
					mixer.update(0);
				}
			})
			.catch(() => {
				// Leave previous preview visible on transient fetch error.
			});
	}

	function handleResize() {
		if (!container || !renderer || !camera) return;
		const w = Math.max(1, container.clientWidth);
		const h = Math.max(1, container.clientHeight);
		camera.aspect = w / h;
		camera.updateProjectionMatrix();
		renderer.setSize(w, h, false);
	}

	function loop() {
		if (disposed || !renderer || !scene || !camera || !turntable) return;
		rafId = requestAnimationFrame(loop);

		const now = performance.now();
		const delta = Math.min(0.05, Math.max(0.001, (now - lastTime) * 0.001));
		lastTime = now;

		if (!dragging) {
			yaw += yawVel * delta;
			yawVel *= Math.exp(-5.5 * delta);
			if (Math.abs(yawVel) < 0.005) yawVel = 0;
		}
		turntable.rotation.y = yaw;

		mixer?.update(delta);
		renderer.render(scene, camera);
	}

	function onPointerDown(e: PointerEvent) {
		dragging = true;
		lastPointerX = e.clientX;
		yawVel = 0;
		(e.currentTarget as HTMLElement)?.setPointerCapture?.(e.pointerId);
	}

	function onPointerMove(e: PointerEvent) {
		if (!dragging) return;
		const dx = e.clientX - lastPointerX;
		lastPointerX = e.clientX;
		const deltaYaw = dx * 0.012;
		yaw += deltaYaw;
		yawVel = deltaYaw * 40;
	}

	function onPointerUp() {
		dragging = false;
	}

	onMount(() => {
		if (!container || !canvasEl) return;

		scene = new THREE.Scene();
		turntable = new THREE.Group();
		scene.add(turntable);

		const w = Math.max(1, container.clientWidth || 300);
		const h = Math.max(1, container.clientHeight || 360);
		camera = new THREE.PerspectiveCamera(34, w / h, 0.1, 30);
		camera.position.set(0, 1.18, 3.65);
		camera.lookAt(0, 0.92, 0);

		renderer = new THREE.WebGLRenderer({
			canvas: canvasEl,
			antialias: true,
			alpha: true,
			powerPreference: 'high-performance'
		});
		renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.5));
		renderer.setSize(w, h, false);
		renderer.outputColorSpace = THREE.SRGBColorSpace;
		renderer.toneMapping = THREE.ACESFilmicToneMapping;
		renderer.toneMappingExposure = 1.08;

		// Campfire-inspired portrait studio lighting
		const hemi = new THREE.HemisphereLight('#bfd6f6', '#4a311e', 0.95);
		const key = new THREE.DirectionalLight('#fff0d8', 1.85);
		key.position.set(2.8, 3.8, 3.4);
		const campfireRim = new THREE.PointLight('#ff9d42', 12, 10, 1.4);
		campfireRim.position.set(-1.9, 0.85, 1.8);
		const backRim = new THREE.DirectionalLight('#8ab4f8', 0.85);
		backRim.position.set(-2.5, 2.5, -3.0);
		scene.add(hemi, key, campfireRim, backRim);

		// Subtle carved dark stone pedestal disc
		const pedestalGeom = new THREE.CylinderGeometry(0.68, 0.76, 0.08, 32);
		const pedestalMat = new THREE.MeshStandardMaterial({
			color: '#2a2420',
			roughness: 0.88,
			metalness: 0.12
		});
		const pedestal = new THREE.Mesh(pedestalGeom, pedestalMat);
		pedestal.position.y = -0.04;
		turntable.add(pedestal);

		const rimGeom = new THREE.TorusGeometry(0.7, 0.015, 8, 48);
		const rimMat = new THREE.MeshStandardMaterial({
			color: '#b88b3d',
			roughness: 0.4,
			metalness: 0.68
		});
		const rim = new THREE.Mesh(rimGeom, rimMat);
		rim.rotation.x = Math.PI / 2;
		rim.position.y = 0.002;
		turntable.add(rim);

		resizeObserver = new ResizeObserver(handleResize);
		resizeObserver.observe(container);

		syncModel(appearance, apiBaseUrl);

		lastTime = performance.now();
		loop();
	});

	$effect(() => {
		const nextApp = appearance;
		const nextApi = apiBaseUrl;
		if (!turntable) return;
		syncModel(nextApp, nextApi);
	});

	onDestroy(() => {
		disposed = true;
		loadSeq++;
		if (rafId !== null) {
			cancelAnimationFrame(rafId);
			rafId = null;
		}
		resizeObserver?.disconnect();
		clearModel();
		scene?.traverse((obj) => {
			if (obj instanceof THREE.Mesh) {
				obj.geometry?.dispose();
				if (Array.isArray(obj.material)) {
					for (const m of obj.material) m.dispose();
				} else {
					obj.material?.dispose();
				}
			}
		});
		renderer?.dispose();
	});
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
	bind:this={container}
	class="relative cursor-grab touch-none select-none active:cursor-grabbing {className}"
	title="Drag to rotate character"
	onpointerdown={onPointerDown}
	onpointermove={onPointerMove}
	onpointerup={onPointerUp}
	onpointercancel={onPointerUp}
>
	<canvas bind:this={canvasEl} class="block h-full w-full"></canvas>
</div>
