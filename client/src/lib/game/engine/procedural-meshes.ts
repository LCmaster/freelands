import * as THREE from 'three';
import type { CreatureVariant, EntityVisualMeta } from '../entity-visuals';
import type { EntitySnapshot } from '../types';

const noopRaycast = () => {};

export interface ProceduralVisualHandle {
	group: THREE.Group;
	doorPivot?: THREE.Group;
	creatureGroup?: THREE.Group;
	setDead?: (dead: boolean) => void;
	dispose: () => void;
}

function makeHandle(
	group: THREE.Group,
	opts: {
		doorPivot?: THREE.Group;
		creatureGroup?: THREE.Group;
		setDead?: (dead: boolean) => void;
	} = {}
): ProceduralVisualHandle {
	group.traverse((obj) => {
		if (obj instanceof THREE.Mesh) {
			obj.raycast = noopRaycast;
		}
	});
	return {
		group,
		doorPivot: opts.doorPivot,
		creatureGroup: opts.creatureGroup,
		setDead: opts.setDead,
		dispose: () => {
			group.traverse((obj) => {
				if (obj instanceof THREE.Mesh) {
					obj.geometry?.dispose();
					if (Array.isArray(obj.material)) {
						for (const m of obj.material) m.dispose();
					} else {
						obj.material?.dispose();
					}
				}
			});
		}
	};
}

function addMesh(
	parent: THREE.Object3D,
	geometry: THREE.BufferGeometry,
	material: THREE.Material,
	pos: [number, number, number] = [0, 0, 0],
	opts: {
		rot?: [number, number, number];
		scale?: [number, number, number];
		cast?: boolean;
		receive?: boolean;
	} = {}
): THREE.Mesh {
	const mesh = new THREE.Mesh(geometry, material);
	mesh.position.set(pos[0], pos[1], pos[2]);
	if (opts.rot) mesh.rotation.set(opts.rot[0], opts.rot[1], opts.rot[2]);
	if (opts.scale) mesh.scale.set(opts.scale[0], opts.scale[1], opts.scale[2]);
	mesh.castShadow = Boolean(opts.cast);
	mesh.receiveShadow = Boolean(opts.receive);
	mesh.raycast = noopRaycast;
	parent.add(mesh);
	return mesh;
}

export function createHumanoidFallback(
	bodyColor: string,
	headColor: string
): ProceduralVisualHandle {
	const group = new THREE.Group();
	const bodyMat = new THREE.MeshStandardMaterial({ color: bodyColor, roughness: 0.6 });
	const headMat = new THREE.MeshStandardMaterial({ color: headColor, roughness: 0.5 });
	const eyeMat = new THREE.MeshStandardMaterial({ color: '#f8fafc', roughness: 0.3 });

	addMesh(group, new THREE.BoxGeometry(1, 1.2, 1), bodyMat, [0, 0.6, 0], {
		cast: true,
		receive: true
	});
	addMesh(group, new THREE.BoxGeometry(0.65, 0.65, 0.65), headMat, [0, 1.525, 0], {
		cast: true,
		receive: true
	});
	addMesh(group, new THREE.BoxGeometry(0.35, 0.14, 0.12), eyeMat, [0, 1.55, 0.35]);

	return makeHandle(group, {
		setDead: (dead) => {
			group.position.y = dead ? 0.5 : 0;
			group.rotation.z = dead ? Math.PI / 2 : 0;
		}
	});
}

export function createCreatureMesh(variant: CreatureVariant): ProceduralVisualHandle {
	const group = new THREE.Group();
	const creatureGroup = new THREE.Group();
	group.add(creatureGroup);

	if (variant === 'rat') {
		const bodyMat = new THREE.MeshStandardMaterial({ color: '#57534e', roughness: 0.75 });
		const snoutMat = new THREE.MeshStandardMaterial({ color: '#57534e', roughness: 0.7 });
		const accentMat = new THREE.MeshStandardMaterial({ color: '#78716c', roughness: 0.75 });
		const tailMat = new THREE.MeshStandardMaterial({ color: '#d6a3a3', roughness: 0.65 });

		addMesh(creatureGroup, new THREE.BoxGeometry(0.36, 0.24, 0.56), bodyMat, [0, 0.14, -0.02], {
			cast: true,
			receive: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.24, 0.18, 0.28), snoutMat, [0, 0.18, 0.34], {
			cast: true,
			receive: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.08, 0.07, 0.08), tailMat, [0, 0.16, 0.5]);
		addMesh(creatureGroup, new THREE.BoxGeometry(0.09, 0.1, 0.06), accentMat, [-0.1, 0.29, 0.24], {
			cast: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.09, 0.1, 0.06), accentMat, [0.1, 0.29, 0.24], {
			cast: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.05, 0.05, 0.55), tailMat, [0, 0.1, -0.54]);

		return makeHandle(group, {
			creatureGroup,
			setDead: (dead) => {
				creatureGroup.rotation.z = dead ? Math.PI / 2 : 0;
				bodyMat.color.set(dead ? '#4b4642' : '#57534e');
				snoutMat.color.set(dead ? '#4b4642' : '#57534e');
				accentMat.color.set(dead ? '#3f3a36' : '#78716c');
				tailMat.color.set(dead ? '#6b5e5a' : '#d6a3a3');
			}
		});
	}

	if (variant === 'wolf') {
		const bodyMat = new THREE.MeshStandardMaterial({ color: '#525b66', roughness: 0.75 });
		const ruffMat = new THREE.MeshStandardMaterial({ color: '#707a87', roughness: 0.8 });
		const darkMat = new THREE.MeshStandardMaterial({ color: '#3f4752', roughness: 0.8 });
		const bellyMat = new THREE.MeshStandardMaterial({ color: '#94a3b8', roughness: 0.85 });
		const eyeMat = new THREE.MeshStandardMaterial({ color: '#f59e0b', roughness: 0.3 });
		const noseMat = new THREE.MeshStandardMaterial({ color: '#1e293b', roughness: 0.45 });

		for (const [lx, lz] of [
			[-0.18, 0.34],
			[0.18, 0.34],
			[-0.18, -0.34],
			[0.18, -0.34]
		]) {
			addMesh(creatureGroup, new THREE.BoxGeometry(0.13, 0.44, 0.14), darkMat, [lx, 0.22, lz], {
				cast: true,
				receive: true
			});
		}
		addMesh(creatureGroup, new THREE.BoxGeometry(0.5, 0.42, 0.96), bodyMat, [0, 0.56, -0.04], {
			cast: true,
			receive: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.56, 0.46, 0.34), ruffMat, [0, 0.6, 0.34], {
			cast: true,
			receive: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.38, 0.08, 0.82), bellyMat, [0, 0.37, -0.02], {
			receive: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.4, 0.36, 0.42), bodyMat, [0, 0.8, 0.62], {
			cast: true,
			receive: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.22, 0.18, 0.3), ruffMat, [0, 0.74, 0.94], {
			cast: true,
			receive: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.1, 0.08, 0.08), noseMat, [0, 0.78, 1.1]);
		addMesh(creatureGroup, new THREE.BoxGeometry(0.06, 0.06, 0.04), eyeMat, [-0.13, 0.85, 0.83]);
		addMesh(creatureGroup, new THREE.BoxGeometry(0.06, 0.06, 0.04), eyeMat, [0.13, 0.85, 0.83]);
		addMesh(creatureGroup, new THREE.BoxGeometry(0.1, 0.18, 0.09), darkMat, [-0.13, 1.04, 0.56], {
			cast: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.1, 0.18, 0.09), darkMat, [0.13, 1.04, 0.56], {
			cast: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.16, 0.16, 0.52), darkMat, [0, 0.6, -0.68], {
			rot: [-0.45, 0, 0],
			cast: true
		});
		addMesh(creatureGroup, new THREE.BoxGeometry(0.13, 0.13, 0.18), bellyMat, [0, 0.5, -0.92], {
			rot: [-0.45, 0, 0],
			cast: true
		});

		return makeHandle(group, {
			creatureGroup,
			setDead: (dead) => {
				creatureGroup.rotation.z = dead ? Math.PI / 2 : 0;
				bodyMat.color.set(dead ? '#474a4f' : '#525b66');
				ruffMat.color.set(dead ? '#595d63' : '#707a87');
				darkMat.color.set(dead ? '#3a3d42' : '#3f4752');
				bellyMat.color.set(dead ? '#64686e' : '#94a3b8');
				eyeMat.color.set(dead ? '#475569' : '#f59e0b');
			}
		});
	}

	const bodyMat = new THREE.MeshStandardMaterial({ color: '#d6c7b2', roughness: 0.7 });
	const accentMat = new THREE.MeshStandardMaterial({ color: '#a8957e', roughness: 0.7 });
	const tailMat = new THREE.MeshStandardMaterial({ color: '#f5f5f4', roughness: 0.75 });

	addMesh(creatureGroup, new THREE.BoxGeometry(0.58, 0.44, 0.78), bodyMat, [0, 0.26, -0.05], {
		cast: true,
		receive: true
	});
	addMesh(creatureGroup, new THREE.BoxGeometry(0.4, 0.36, 0.4), bodyMat, [0, 0.5, 0.32], {
		cast: true,
		receive: true
	});
	addMesh(creatureGroup, new THREE.BoxGeometry(0.1, 0.28, 0.1), accentMat, [-0.1, 0.78, 0.28], {
		cast: true
	});
	addMesh(creatureGroup, new THREE.BoxGeometry(0.1, 0.28, 0.1), accentMat, [0.1, 0.78, 0.28], {
		cast: true
	});
	addMesh(creatureGroup, new THREE.BoxGeometry(0.2, 0.2, 0.2), tailMat, [0, 0.24, -0.5]);

	return makeHandle(group, {
		creatureGroup,
		setDead: (dead) => {
			creatureGroup.rotation.z = dead ? Math.PI / 2 : 0;
			bodyMat.color.set(dead ? '#6b645c' : '#d6c7b2');
			accentMat.color.set(dead ? '#524c46' : '#a8957e');
		}
	});
}

export function createWorldItemMesh(variant: 'item' | 'loot_bag'): ProceduralVisualHandle {
	const group = new THREE.Group();

	if (variant === 'loot_bag') {
		addMesh(
			group,
			new THREE.RingGeometry(0.34, 0.46, 24),
			new THREE.MeshBasicMaterial({
				color: '#f59e0b',
				transparent: true,
				opacity: 0.38,
				side: THREE.DoubleSide
			}),
			[0, 0.02, 0],
			{ rot: [-Math.PI / 2, 0, 0] }
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(0.34, 0.36, 0.14, 14),
			new THREE.MeshStandardMaterial({ color: '#4a2511', roughness: 0.9 }),
			[0, 0.07, 0],
			{ cast: true, receive: true }
		);
		addMesh(
			group,
			new THREE.SphereGeometry(0.36, 14, 10),
			new THREE.MeshStandardMaterial({ color: '#783f1d', roughness: 0.82 }),
			[0, 0.28, 0],
			{ scale: [1.08, 0.86, 0.96], cast: true, receive: true }
		);
		const strapMat = new THREE.MeshStandardMaterial({ color: '#592c12', roughness: 0.86 });
		addMesh(group, new THREE.SphereGeometry(0.365, 12, 8), strapMat, [0, 0.27, 0], {
			scale: [1.1, 0.88, 0.26],
			cast: true
		});
		addMesh(group, new THREE.SphereGeometry(0.365, 12, 8), strapMat, [0, 0.27, 0], {
			scale: [0.26, 0.88, 0.98],
			cast: true
		});
		addMesh(
			group,
			new THREE.CylinderGeometry(0.13, 0.16, 0.08, 12),
			new THREE.MeshStandardMaterial({
				color: '#eab308',
				emissive: '#854d0e',
				emissiveIntensity: 0.25,
				metalness: 0.6,
				roughness: 0.35
			}),
			[0, 0.54, 0],
			{ cast: true }
		);
		addMesh(
			group,
			new THREE.BoxGeometry(0.09, 0.08, 0.08),
			new THREE.MeshStandardMaterial({ color: '#facc15', metalness: 0.55, roughness: 0.35 }),
			[0, 0.54, 0.15],
			{ cast: true }
		);
		const cordMat = new THREE.MeshStandardMaterial({
			color: '#d97706',
			metalness: 0.45,
			roughness: 0.45
		});
		addMesh(group, new THREE.CylinderGeometry(0.022, 0.022, 0.2, 6), cordMat, [-0.06, 0.43, 0.2], {
			rot: [-0.35, 0, 0.28]
		});
		addMesh(group, new THREE.CylinderGeometry(0.022, 0.022, 0.2, 6), cordMat, [0.06, 0.43, 0.2], {
			rot: [-0.35, 0, -0.28]
		});
		addMesh(
			group,
			new THREE.CylinderGeometry(0.24, 0.12, 0.16, 12),
			new THREE.MeshStandardMaterial({ color: '#9a5628', roughness: 0.85 }),
			[0, 0.65, 0],
			{ cast: true }
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(0.18, 0.14, 0.02, 12),
			new THREE.MeshStandardMaterial({ color: '#2e1508', roughness: 0.95 }),
			[0, 0.725, 0]
		);
		return makeHandle(group);
	}

	addMesh(
		group,
		new THREE.BoxGeometry(0.42, 0.28, 0.3),
		new THREE.MeshStandardMaterial({ color: '#784421', roughness: 0.85 }),
		[0, 0.14, 0],
		{ cast: true, receive: true }
	);
	addMesh(
		group,
		new THREE.BoxGeometry(0.14, 0.08, 0.08),
		new THREE.MeshStandardMaterial({ color: '#d4a74a', roughness: 0.45, metalness: 0.5 }),
		[0, 0.24, 0.12],
		{ cast: true, receive: true }
	);
	return makeHandle(group);
}

export function createBuildingMesh(
	entity: EntitySnapshot,
	meta: EntityVisualMeta
): ProceduralVisualHandle {
	const group = new THREE.Group();

	if (entity.kind === 'location') {
		if (meta.isContemplationHall) {
			addMesh(
				group,
				new THREE.BoxGeometry(6, 3.8, 6),
				new THREE.MeshStandardMaterial({ color: '#6b6560', roughness: 0.85 }),
				[0, 1.9, 0],
				{ cast: true, receive: true }
			);
			addMesh(
				group,
				new THREE.BoxGeometry(6.5, 0.35, 6.5),
				new THREE.MeshStandardMaterial({ color: '#272d47', roughness: 0.78 }),
				[0, 3.95, 0],
				{ cast: true }
			);
			addMesh(
				group,
				new THREE.CylinderGeometry(2.55, 2.65, 0.14, 24),
				new THREE.MeshStandardMaterial({ color: '#c49a45', metalness: 0.72, roughness: 0.32 }),
				[0, 4.15, 0]
			);
			addMesh(
				group,
				new THREE.SphereGeometry(2.4, 24, 14, 0, Math.PI * 2, 0, Math.PI / 2),
				new THREE.MeshStandardMaterial({ color: '#1f2947', roughness: 0.65, metalness: 0.18 }),
				[0, 4.2, 0],
				{ cast: true }
			);
			const ribMat = new THREE.MeshStandardMaterial({
				color: '#d4a84f',
				metalness: 0.78,
				roughness: 0.28
			});
			addMesh(group, new THREE.TorusGeometry(2.42, 0.06, 8, 24, Math.PI), ribMat, [0, 4.2, 0]);
			addMesh(group, new THREE.TorusGeometry(2.42, 0.06, 8, 24, Math.PI), ribMat, [0, 4.2, 0], {
				rot: [0, Math.PI / 2, 0]
			});
			addMesh(
				group,
				new THREE.CylinderGeometry(0.04, 0.14, 0.75, 10),
				new THREE.MeshStandardMaterial({ color: '#d4a84f', metalness: 0.8, roughness: 0.25 }),
				[0, 6.85, 0],
				{ cast: true }
			);
			addMesh(
				group,
				new THREE.SphereGeometry(0.14, 12, 10),
				new THREE.MeshStandardMaterial({ color: '#f2c86b', metalness: 0.85, roughness: 0.2 }),
				[0, 7.25, 0]
			);
		} else {
			addMesh(
				group,
				new THREE.BoxGeometry(6, 3.6, 6),
				new THREE.MeshStandardMaterial({ color: '#78716c', roughness: 0.85 }),
				[0, 1.8, 0],
				{ cast: true, receive: true }
			);
			addMesh(
				group,
				new THREE.BoxGeometry(6.6, 0.8, 6.6),
				new THREE.MeshStandardMaterial({
					color: meta.isOutfitter ? '#1e3a5f' : '#991b1b',
					roughness: 0.8
				}),
				[0, 4.0, 0],
				{ cast: true }
			);
		}
		return makeHandle(group);
	}

	if (meta.isAstrolabeTable) {
		addMesh(
			group,
			new THREE.RingGeometry(4.35, 4.52, 48),
			new THREE.MeshStandardMaterial({
				color: '#e6b95c',
				emissive: '#8a621c',
				emissiveIntensity: 0.45,
				transparent: true,
				opacity: 0.42,
				roughness: 0.4
			}),
			[0, 0.03, 0],
			{ rot: [-Math.PI / 2, 0, 0], receive: true }
		);
		addMesh(
			group,
			new THREE.RingGeometry(1.65, 1.76, 32),
			new THREE.MeshStandardMaterial({
				color: '#b88d3a',
				transparent: true,
				opacity: 0.35,
				roughness: 0.5
			}),
			[0, 0.025, 0],
			{ rot: [-Math.PI / 2, 0, 0] }
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(1.38, 1.5, 0.28, 8),
			new THREE.MeshStandardMaterial({ color: '#44403c', roughness: 0.82 }),
			[0, 0.14, 0],
			{ cast: true, receive: true }
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(0.72, 0.92, 0.82, 8),
			new THREE.MeshStandardMaterial({ color: '#3b2f24', roughness: 0.78 }),
			[0, 0.68, 0],
			{ cast: true, receive: true }
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(1.18, 1.08, 0.14, 16),
			new THREE.MeshStandardMaterial({ color: '#271e16', roughness: 0.72 }),
			[0, 1.14, 0],
			{ cast: true, receive: true }
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(1.22, 1.22, 0.08, 24, 1, true),
			new THREE.MeshStandardMaterial({ color: '#c99b3f', metalness: 0.78, roughness: 0.28 }),
			[0, 1.15, 0]
		);
		const orbGroup = new THREE.Group();
		orbGroup.position.y = 1.82;
		addMesh(
			orbGroup,
			new THREE.TorusGeometry(0.76, 0.045, 10, 32),
			new THREE.MeshStandardMaterial({ color: '#d4a84f', metalness: 0.82, roughness: 0.24 }),
			[0, 0, 0],
			{ rot: [Math.PI / 2, 0, 0] }
		);
		addMesh(
			orbGroup,
			new THREE.TorusGeometry(0.62, 0.04, 10, 28),
			new THREE.MeshStandardMaterial({ color: '#e0bc6c', metalness: 0.82, roughness: 0.22 }),
			[0, 0, 0],
			{ rot: [0.6, 0.35, 0] }
		);
		addMesh(
			orbGroup,
			new THREE.TorusGeometry(0.46, 0.035, 10, 24),
			new THREE.MeshStandardMaterial({ color: '#b88934', metalness: 0.8, roughness: 0.28 }),
			[0, 0, 0],
			{ rot: [-0.45, 0.9, 0.4] }
		);
		addMesh(
			orbGroup,
			new THREE.SphereGeometry(0.17, 16, 14),
			new THREE.MeshStandardMaterial({
				color: '#fde68a',
				emissive: '#f59e0b',
				emissiveIntensity: 0.85,
				roughness: 0.2,
				metalness: 0.35
			})
		);
		group.add(orbGroup);
		return makeHandle(group);
	}

	if (meta.isBookshelf) {
		addMesh(
			group,
			new THREE.BoxGeometry(2.4, 2.6, 0.1),
			new THREE.MeshStandardMaterial({ color: '#3b2616', roughness: 0.85 }),
			[0, 1.3, -0.26],
			{ cast: true, receive: true }
		);
		const sideMat = new THREE.MeshStandardMaterial({ color: '#4a301c', roughness: 0.82 });
		addMesh(group, new THREE.BoxGeometry(0.12, 2.6, 0.62), sideMat, [-1.15, 1.3, 0], {
			cast: true,
			receive: true
		});
		addMesh(group, new THREE.BoxGeometry(0.12, 2.6, 0.62), sideMat, [1.15, 1.3, 0], {
			cast: true,
			receive: true
		});
		const shelfMat = new THREE.MeshStandardMaterial({ color: '#573920', roughness: 0.8 });
		for (const shelfY of [0.1, 0.72, 1.32, 1.92, 2.54]) {
			addMesh(group, new THREE.BoxGeometry(2.42, 0.1, 0.64), shelfMat, [0, shelfY, 0], {
				cast: true,
				receive: true
			});
		}
		for (const [rowIdx, rowY] of [0.4, 1.0, 1.6, 2.2].entries()) {
			const c1 = rowIdx % 2 === 0 ? '#7f1d1d' : '#1e3a5f';
			const c2 = rowIdx % 2 === 0 ? '#365314' : '#78350f';
			const c3 = rowIdx % 2 === 0 ? '#4c1d95' : '#7f1d1d';
			const c4 = rowIdx % 2 === 0 ? '#78350f' : '#1e3a5f';
			addMesh(
				group,
				new THREE.BoxGeometry(0.42, 0.42, 0.36),
				new THREE.MeshStandardMaterial({ color: c1, roughness: 0.88 }),
				[-0.78, rowY, 0.02]
			);
			addMesh(
				group,
				new THREE.BoxGeometry(0.48, 0.38, 0.34),
				new THREE.MeshStandardMaterial({ color: c2, roughness: 0.88 }),
				[-0.25, rowY - 0.02, 0.04]
			);
			addMesh(
				group,
				new THREE.BoxGeometry(0.45, 0.44, 0.36),
				new THREE.MeshStandardMaterial({ color: c3, roughness: 0.88 }),
				[0.3, rowY + 0.01, 0.02]
			);
			addMesh(
				group,
				new THREE.BoxGeometry(0.38, 0.36, 0.34),
				new THREE.MeshStandardMaterial({ color: c4, roughness: 0.88 }),
				[0.8, rowY - 0.03, 0.04]
			);
		}
		return makeHandle(group);
	}

	if (meta.isStudyLectern) {
		addMesh(
			group,
			new THREE.CylinderGeometry(0.36, 0.42, 0.16, 8),
			new THREE.MeshStandardMaterial({ color: '#3b2616', roughness: 0.82 }),
			[0, 0.08, 0],
			{ cast: true, receive: true }
		);
		addMesh(
			group,
			new THREE.BoxGeometry(0.2, 0.88, 0.2),
			new THREE.MeshStandardMaterial({ color: '#4a301c', roughness: 0.82 }),
			[0, 0.58, 0],
			{ cast: true, receive: true }
		);
		const desk = new THREE.Group();
		desk.position.set(0, 1.06, 0);
		desk.rotation.x = 0.42;
		addMesh(
			desk,
			new THREE.BoxGeometry(0.76, 0.08, 0.54),
			new THREE.MeshStandardMaterial({ color: '#5c3a21', roughness: 0.78 }),
			[0, 0, 0],
			{ cast: true, receive: true }
		);
		addMesh(
			desk,
			new THREE.BoxGeometry(0.26, 0.04, 0.36),
			new THREE.MeshStandardMaterial({ color: '#eadbb8', roughness: 0.92 }),
			[-0.14, 0.06, 0]
		);
		addMesh(
			desk,
			new THREE.BoxGeometry(0.26, 0.04, 0.36),
			new THREE.MeshStandardMaterial({ color: '#e3d0a6', roughness: 0.92 }),
			[0.14, 0.06, 0]
		);
		addMesh(
			desk,
			new THREE.BoxGeometry(0.04, 0.05, 0.38),
			new THREE.MeshStandardMaterial({ color: '#6b3e1f', roughness: 0.85 }),
			[0, 0.05, 0]
		);
		group.add(desk);
		return makeHandle(group);
	}

	if (meta.isFountain) {
		addMesh(
			group,
			new THREE.BoxGeometry(3.2, 0.6, 3.2),
			new THREE.MeshStandardMaterial({ color: '#94a3b8', roughness: 0.8 }),
			[0, 0.3, 0],
			{ cast: true, receive: true }
		);
		addMesh(
			group,
			new THREE.BoxGeometry(2.4, 0.3, 2.4),
			new THREE.MeshStandardMaterial({ color: '#38bdf8', roughness: 0.25 }),
			[0, 0.65, 0]
		);
		return makeHandle(group);
	}

	if (meta.isDoor) {
		const doorPivot = new THREE.Group();
		doorPivot.position.set(-0.7, 0, 0);
		addMesh(
			doorPivot,
			new THREE.BoxGeometry(1.4, 2.2, 0.3),
			new THREE.MeshStandardMaterial({ color: '#713f12', roughness: 0.75 }),
			[0.7, 1.1, 0],
			{ cast: true }
		);
		group.add(doorPivot);
		return makeHandle(group, { doorPivot });
	}

	if (meta.isWoodenCrate) {
		addMesh(
			group,
			new THREE.BoxGeometry(0.92, 0.9, 0.92),
			new THREE.MeshStandardMaterial({ color: '#a16207', roughness: 0.85 }),
			[0, 0.52, 0],
			{ cast: true, receive: true }
		);
		const frameMat = new THREE.MeshStandardMaterial({ color: '#713f12', roughness: 0.8 });
		for (const y of [0.06, 0.98]) {
			addMesh(group, new THREE.BoxGeometry(1.06, 0.12, 0.12), frameMat, [0, y, -0.47], {
				cast: true,
				receive: true
			});
			addMesh(group, new THREE.BoxGeometry(1.06, 0.12, 0.12), frameMat, [0, y, 0.47], {
				cast: true,
				receive: true
			});
			addMesh(group, new THREE.BoxGeometry(0.12, 0.12, 0.82), frameMat, [-0.47, y, 0], {
				cast: true,
				receive: true
			});
			addMesh(group, new THREE.BoxGeometry(0.12, 0.12, 0.82), frameMat, [0.47, y, 0], {
				cast: true,
				receive: true
			});
		}
		for (const [px, pz] of [
			[-0.47, -0.47],
			[0.47, -0.47],
			[-0.47, 0.47],
			[0.47, 0.47]
		]) {
			addMesh(group, new THREE.BoxGeometry(0.12, 0.8, 0.12), frameMat, [px, 0.52, pz], {
				cast: true,
				receive: true
			});
		}
		const slatMat = new THREE.MeshStandardMaterial({ color: '#b47619', roughness: 0.82 });
		for (const sz of [-0.27, 0, 0.27]) {
			addMesh(group, new THREE.BoxGeometry(0.82, 0.04, 0.23), slatMat, [0, 0.99, sz], {
				cast: true,
				receive: true
			});
		}
		const braceMat = new THREE.MeshStandardMaterial({ color: '#854d0e', roughness: 0.82 });
		addMesh(group, new THREE.BoxGeometry(0.95, 0.1, 0.04), braceMat, [0, 0.52, 0.48], {
			rot: [0, 0, Math.PI / 4],
			cast: true,
			receive: true
		});
		addMesh(group, new THREE.BoxGeometry(0.95, 0.1, 0.04), braceMat, [0, 0.52, -0.48], {
			rot: [0, 0, Math.PI / 4],
			cast: true,
			receive: true
		});
		addMesh(group, new THREE.BoxGeometry(0.04, 0.1, 0.95), braceMat, [0.48, 0.52, 0], {
			rot: [Math.PI / 4, 0, 0],
			cast: true,
			receive: true
		});
		addMesh(group, new THREE.BoxGeometry(0.04, 0.1, 0.95), braceMat, [-0.48, 0.52, 0], {
			rot: [Math.PI / 4, 0, 0],
			cast: true,
			receive: true
		});
		return makeHandle(group);
	}

	if (meta.isProvisionBarrel) {
		addMesh(
			group,
			new THREE.CylinderGeometry(0.42, 0.38, 1.05, 14),
			new THREE.MeshStandardMaterial({ color: '#854d0e', roughness: 0.8 }),
			[0, 0.525, 0],
			{ cast: true, receive: true }
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(0.35, 0.35, 0.04, 14),
			new THREE.MeshStandardMaterial({ color: '#5c2e0e', roughness: 0.85 }),
			[0, 1.04, 0]
		);
		const hoopMat = new THREE.MeshStandardMaterial({
			color: '#334155',
			metalness: 0.5,
			roughness: 0.45
		});
		addMesh(group, new THREE.CylinderGeometry(0.435, 0.43, 0.08, 14), hoopMat, [0, 0.78, 0]);
		addMesh(group, new THREE.CylinderGeometry(0.415, 0.41, 0.08, 14), hoopMat, [0, 0.26, 0]);
		return makeHandle(group);
	}

	if (meta.isGrainSack) {
		addMesh(
			group,
			new THREE.SphereGeometry(0.48, 14, 10),
			new THREE.MeshStandardMaterial({ color: '#c2a278', roughness: 0.95 }),
			[0, 0.36, 0],
			{ scale: [1.05, 0.78, 0.95], cast: true, receive: true }
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(0.14, 0.18, 0.08, 10),
			new THREE.MeshStandardMaterial({ color: '#78350f', roughness: 0.9 }),
			[0, 0.72, 0]
		);
		addMesh(
			group,
			new THREE.CylinderGeometry(0.24, 0.13, 0.16, 10),
			new THREE.MeshStandardMaterial({ color: '#d4b88c', roughness: 0.95 }),
			[0, 0.83, 0],
			{ cast: true }
		);
		return makeHandle(group);
	}

	addMesh(
		group,
		new THREE.BoxGeometry(1.2, 1.2, 1.2),
		new THREE.MeshStandardMaterial({ color: '#64748b', roughness: 0.7 }),
		[0, 0.6, 0],
		{ cast: true }
	);
	return makeHandle(group);
}
