export type EntityKind = 'player' | 'npc' | 'creature' | 'object' | 'location';

export interface Vec3Data {
	x: number;
	y: number;
	z: number;
}

// Rotations are stored as intrinsic XYZ Euler angles in degrees (matching Three.js THREE.Euler).
export interface TransformData {
	position: Vec3Data;
	rotation?: Vec3Data;
	scale?: Vec3Data;
}

export interface SpawnPointData {
	position: Vec3Data;
	rotation?: Vec3Data;
}

export interface MovementComponentData {
	speed: number;
	path?: Vec3Data[];
	next_waypoint?: number;
}

export interface HealthComponentData {
	current: number;
	maximum: number;
}

export interface InteractableComponentData {
	action: string;
	label: string;
	range: number;
}

export interface DoorComponentData {
	is_open: boolean;
	open_label?: string;
	close_label?: string;
}

export interface LockComponentData {
	locked: boolean;
	key_id?: string;
	locked_message?: string;
}

export interface PortalComponentData {
	target_stage_id: string;
	target_spawn?: string;
}

export interface DialogueComponentData {
	greeting: string;
}

export interface ComponentMap {
	movement?: MovementComponentData;
	health?: HealthComponentData;
	interactable?: InteractableComponentData;
	door?: DoorComponentData;
	lock?: LockComponentData;
	portal?: PortalComponentData;
	dialogue?: DialogueComponentData;
}

export type ComponentName = keyof ComponentMap;

export interface ArchetypeDef {
	id: string;
	name: string;
	kind: EntityKind;
	category?: string;
	model?: string;
	thumbnail?: string;
	components?: ComponentMap;
}

export interface ArchetypeCatalogFile {
	version: number;
	archetypes: ArchetypeDef[];
}

export interface StageEntityDef {
	id: string;
	name?: string;
	kind?: EntityKind;
	archetype_id?: string;
	parent_id?: string;
	transform: TransformData;
	components?: ComponentMap;
}

export interface StageFile {
	version: number;
	id: string;
	slug: string;
	name: string;
	width: number;
	height: number;
	spawn_points?: Record<string, SpawnPointData>;
	entities?: StageEntityDef[];
}
