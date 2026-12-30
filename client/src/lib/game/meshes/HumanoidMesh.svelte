<script lang="ts">
	import { T, useTask } from '@threlte/core';
	import { onDestroy, untrack } from 'svelte';
	import * as THREE from 'three';
	import { instantiateCharacterModel, loadCharacterAnimations } from '../character-visual-loader';

	interface Props {
		entityId: string;
		assetUrl: string;
		animationsUrl: string;
		defaultIdleClip: string;
		useSwordCombat: boolean;
		isDead: boolean;
		getMoveSpeed: () => number;
		lastHit?: { damage: number; seq: number };
		lastAttack?: { seq: number };
		fallbackBodyColor: string;
		fallbackHeadColor: string;
	}

	let {
		entityId,
		assetUrl,
		animationsUrl,
		defaultIdleClip,
		useSwordCombat,
		isDead,
		getMoveSpeed,
		lastHit,
		lastAttack,
		fallbackBodyColor,
		fallbackHeadColor
	}: Props = $props();

	let modelRoot = $state<THREE.Group | null>(null);
	let activeRoot: THREE.Group | null = null;
	let loadedKey = '';
	let mixer: THREE.AnimationMixer | null = null;
	let actions: Record<string, THREE.AnimationAction> = {};
	let currentBaseClip = '';
	let activeOneShot: THREE.AnimationAction | null = null;
	let oneShotRemaining = 0;
	let isShowingDeath = false;
	let trackedHitSeq = $state(-1);
	let trackedAttackSeq = $state(-1);

	function hashPhase(id: string): number {
		let h = 2166136261;
		for (let i = 0; i < id.length; i++) {
			h ^= id.charCodeAt(i);
			h = Math.imul(h, 16777619);
		}
		return ((h >>> 0) % 1000) / 1000;
	}

	function cleanupMixer() {
		if (mixer && activeRoot) {
			mixer.stopAllAction();
			mixer.uncacheRoot(activeRoot);
		}
		activeRoot = null;
		mixer = null;
		actions = {};
		currentBaseClip = '';
		activeOneShot = null;
		oneShotRemaining = 0;
		isShowingDeath = false;
	}

	function playLoopClip(clipName: string, fadeSec = 0.18, seedPhase = false) {
		const next = actions[clipName] ?? actions['Idle_Loop'];
		if (!next) return;
		if (currentBaseClip === next.getClip().name && !isShowingDeath) return;

		const prev = currentBaseClip ? actions[currentBaseClip] : undefined;
		next.reset();
		next.setLoop(THREE.LoopRepeat, Infinity);
		next.clampWhenFinished = false;
		next.enabled = true;
		next.setEffectiveWeight(1);
		if (seedPhase) {
			next.time = next.getClip().duration * hashPhase(entityId);
		}
		next.play();
		if (prev && prev !== next) {
			prev.crossFadeTo(next, fadeSec, false);
		}
		currentBaseClip = next.getClip().name;
		isShowingDeath = false;
	}

	function triggerOneShot(clipName: string, fadeSec = 0.1) {
		if (isDead || isShowingDeath) return;
		const next = actions[clipName];
		if (!next) return;

		if (activeOneShot && activeOneShot !== next) {
			activeOneShot.fadeOut(fadeSec);
		}
		const base = currentBaseClip ? actions[currentBaseClip] : undefined;
		if (base && base !== next) {
			base.fadeOut(fadeSec);
		}

		next.reset();
		next.setLoop(THREE.LoopOnce, 1);
		next.clampWhenFinished = false;
		next.enabled = true;
		next.setEffectiveWeight(1);
		next.fadeIn(fadeSec).play();
		activeOneShot = next;
		oneShotRemaining = Math.max(0.15, next.getClip().duration - fadeSec);
	}

	$effect(() => {
		const url = assetUrl;
		const animUrl = animationsUrl;
		const nextKey = `${url}|${animUrl}`;
		if (nextKey === loadedKey && activeRoot) {
			return;
		}
		loadedKey = nextKey;
		const idleClip = untrack(() => defaultIdleClip);
		let cancelled = false;

		cleanupMixer();
		if (untrack(() => modelRoot) !== null) {
			modelRoot = null;
		}

		Promise.all([instantiateCharacterModel(url), loadCharacterAnimations(animUrl)])
			.then(([instance, clips]) => {
				if (cancelled) return;
				activeRoot = instance;
				modelRoot = instance;
				mixer = new THREE.AnimationMixer(instance);
				actions = {};
				for (const [name, clip] of clips.entries()) {
					actions[name] = mixer.clipAction(clip);
				}

				if (isDead) {
					const death = actions['Death01'];
					if (death) {
						death.reset();
						death.setLoop(THREE.LoopOnce, 1);
						death.clampWhenFinished = true;
						death.play();
						death.time = death.getClip().duration;
						isShowingDeath = true;
					}
				} else {
					playLoopClip(idleClip, 0.0, true);
				}
			})
			.catch(() => {
				// Keep stacked-cube fallback visible if asset fetch fails.
			});

		return () => {
			cancelled = true;
			cleanupMixer();
		};
	});

	$effect(() => {
		if (lastHit && lastHit.seq !== trackedHitSeq) {
			const isInitial = trackedHitSeq === -1;
			trackedHitSeq = lastHit.seq;
			if (!isInitial && !isDead) {
				triggerOneShot('Hit_Chest', 0.1);
			}
		}
	});

	$effect(() => {
		if (lastAttack && lastAttack.seq !== trackedAttackSeq) {
			const isInitial = trackedAttackSeq === -1;
			trackedAttackSeq = lastAttack.seq;
			if (!isInitial && !isDead) {
				triggerOneShot(useSwordCombat ? 'Sword_Attack' : 'Punch_Jab', 0.1);
			}
		}
	});

	useTask((delta) => {
		if (!mixer) return;

		if (isDead) {
			if (!isShowingDeath) {
				const death = actions['Death01'];
				if (death) {
					const prev = activeOneShot ?? (currentBaseClip ? actions[currentBaseClip] : null);
					death.reset();
					death.setLoop(THREE.LoopOnce, 1);
					death.clampWhenFinished = true;
					death.enabled = true;
					death.setEffectiveWeight(1);
					death.play();
					if (prev && prev !== death) {
						prev.crossFadeTo(death, 0.16, false);
					}
					activeOneShot = null;
					oneShotRemaining = 0;
					isShowingDeath = true;
				}
			}
			mixer.update(delta);
			return;
		}

		const speed = getMoveSpeed();
		if (activeOneShot) {
			oneShotRemaining -= delta;
			if (oneShotRemaining <= 0) {
				const desired =
					speed > 2.6 ? 'Jog_Fwd_Loop' : speed > 0.25 ? 'Walk_Loop' : defaultIdleClip;
				const next = actions[desired] ?? actions['Idle_Loop'];
				if (next) {
					next.reset();
					next.setLoop(THREE.LoopRepeat, Infinity);
					next.enabled = true;
					next.setEffectiveWeight(1);
					next.fadeIn(0.14).play();
					currentBaseClip = next.getClip().name;
				}
				activeOneShot.fadeOut(0.14);
				activeOneShot = null;
				oneShotRemaining = 0;
			}
		} else {
			const desired =
				speed > 2.6 ? 'Jog_Fwd_Loop' : speed > 0.25 ? 'Walk_Loop' : defaultIdleClip;
			playLoopClip(desired, 0.18, false);
		}

		mixer.update(delta);
	});

	onDestroy(() => {
		loadedKey = '';
		cleanupMixer();
	});
</script>

{#if modelRoot}
	<T is={modelRoot} />
{:else}
	<!-- Stacked-cube fallback while GLB loads or during SSR -->
	<T.Group position.y={isDead ? 0.5 : 0} rotation.z={isDead ? Math.PI / 2 : 0}>
		<T.Mesh position.y={0.6} castShadow receiveShadow>
			<T.BoxGeometry args={[1, 1.2, 1]} />
			<T.MeshStandardMaterial color={fallbackBodyColor} roughness={0.6} />
		</T.Mesh>
		<T.Mesh position.y={1.525} castShadow receiveShadow>
			<T.BoxGeometry args={[0.65, 0.65, 0.65]} />
			<T.MeshStandardMaterial color={fallbackHeadColor} roughness={0.5} />
		</T.Mesh>
		<T.Mesh position={[0, 1.55, 0.35]}>
			<T.BoxGeometry args={[0.35, 0.14, 0.12]} />
			<T.MeshStandardMaterial color="#f8fafc" roughness={0.3} />
		</T.Mesh>
	</T.Group>
{/if}
