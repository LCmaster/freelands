import {
	clampProficiency,
	getNodeRequiredProficiency,
	getStratumForProficiency
} from './evaluation';
import type {
	DisciplinePresentation,
	DisciplineSeamPresentation,
	GraphBounds,
	KnowledgeGraphDataset,
	KnowledgeNode,
	Stratum,
	ThematicTriadPresentation
} from './types';

export const HUB_RADIUS = 112;
export const SECTOR_LABEL_RADIUS = 246;
export const SEAM_MARKER_RADIUS = 318;
export const MIN_NODE_RADIUS = 380;
// 50 * 3.25 = 162.5px exceeds the worst-case diagonal clearance (~159px) of 148x58 plaques at any angle.
export const PROFICIENCY_RADIUS_PER_POINT = 3.25;
export const RADIAL_NODE_WIDTH = 148;
export const RADIAL_NODE_HEIGHT = 58;
export const LATERAL_NODE_GAP = 18;
export const STRATUM_RING_THRESHOLDS = [0, 200, 400, 600, 800] as const;

// Minimum guaranteed center-to-center chord spacing between side-by-side nodes at any angle.
const MIN_LATERAL_CHORD = RADIAL_NODE_WIDTH + LATERAL_NODE_GAP;

// Start Heavy Arms at -130° so Heavy Arms, Blades, and Stealth span the upper arc of the closed ring.
const START_ANGLE = -Math.PI / 2 - (Math.PI * 2) / 9;
const CROSS_EDGE_MIN_RADIUS = SECTOR_LABEL_RADIUS + 70;

export interface RadialSectorLayout {
	disciplineId: string;
	index: number;
	centerAngle: number;
	startAngle: number;
	endAngle: number;
	labelX: number;
	labelY: number;
}

export interface RadialSeamLayout {
	seam: DisciplineSeamPresentation;
	angle: number;
	markerX: number;
	markerY: number;
}

export interface RadialTriadLayout {
	triad: ThematicTriadPresentation;
	startAngle: number;
	endAngle: number;
	midAngle: number;
	arcRadius: number;
	labelX: number;
	labelY: number;
}

export interface RadialStratumRing {
	stratum: Stratum;
	proficiency: number;
	radius: number;
}

export interface RadialNodeLayout {
	nodeId: string;
	primaryDisciplineId: string;
	sectorIndex: number;
	seamId: string | null;
	requiredProficiency: number;
	stratum: Stratum;
	radius: number;
	angle: number;
	x: number;
	y: number;
	isHybrid: boolean;
}

export interface RadialGraphLayout {
	sectors: RadialSectorLayout[];
	sectorsByDisciplineId: Record<string, RadialSectorLayout>;
	seams: RadialSeamLayout[];
	seamsById: Record<string, RadialSeamLayout>;
	triads: RadialTriadLayout[];
	stratumRings: RadialStratumRing[];
	nodes: RadialNodeLayout[];
	nodesById: Record<string, RadialNodeLayout>;
	outerRadius: number;
	bounds: GraphBounds;
}

/** Wraps an angle in radians to `(-π, π]`. */
export function normalizeAngle(rad: number): number {
	let a = rad % (Math.PI * 2);
	if (a <= -Math.PI) a += Math.PI * 2;
	if (a > Math.PI) a -= Math.PI * 2;
	return a;
}

/** Baseline monotonic mapping from a node's required proficiency (`0..999`) to radial distance. */
export function radiusForProficiency(proficiency: number): number {
	return MIN_NODE_RADIUS + clampProficiency(proficiency) * PROFICIENCY_RADIUS_PER_POINT;
}

/** Returns true iff two disciplines are directly adjacent via `leftId`/`rightId` on the closed ring. */
export function areAdjacentDisciplines(
	aId: string,
	bId: string,
	dataset: KnowledgeGraphDataset
): boolean {
	if (aId === bId) return false;
	const a = dataset.disciplines.find((d) => d.id === aId);
	if (!a) return false;
	return a.leftId === bId || a.rightId === bId;
}

/** Returns the adjacent seam definition when `disciplineIds` is an adjacent pair, otherwise `null`. */
export function findAdjacentSeam(
	disciplineIds: string[],
	dataset: KnowledgeGraphDataset
): DisciplineSeamPresentation | null {
	if (disciplineIds.length !== 2) return null;
	const [a, b] = disciplineIds;
	if (!areAdjacentDisciplines(a, b, dataset)) return null;
	return (
		dataset.seams.find(
			(s) =>
				(s.leftDisciplineId === a && s.rightDisciplineId === b) ||
				(s.leftDisciplineId === b && s.rightDisciplineId === a)
		) ?? null
	);
}

/** Walks `rightId` links starting at `disciplines[0]` to produce the closed clockwise ring order. */
function orderDisciplinesClockwise(
	disciplines: DisciplinePresentation[]
): DisciplinePresentation[] {
	if (disciplines.length === 0) return [];
	const byId = new Map<string, DisciplinePresentation>();
	for (const d of disciplines) {
		byId.set(d.id, d);
	}

	const ordered: DisciplinePresentation[] = [];
	const visited = new Set<string>();
	let current: DisciplinePresentation | undefined = disciplines[0];

	while (current && !visited.has(current.id)) {
		ordered.push(current);
		visited.add(current.id);
		current = byId.get(current.rightId);
	}

	if (ordered.length !== disciplines.length) {
		return [...disciplines];
	}
	return ordered;
}

/**
 * Computes a deterministic, input-order-independent closed-ring radial layout.
 *
 * Progression position (radius) is determined exclusively by each node's required
 * proficiency: identical requirements always share the exact same radial distance.
 * Lateral position (angle) distributes nodes sharing a requirement side by side
 * within their sector or seam — never staggering them radially.
 */
export function computeRadialLayout(dataset: KnowledgeGraphDataset): RadialGraphLayout {
	const orderedDisciplines = orderDisciplinesClockwise(dataset.disciplines);
	const disciplineCount = Math.max(1, orderedDisciplines.length);
	const sectorArc = (Math.PI * 2) / disciplineCount;

	// Non-overlapping angular budgets so sectors and adjacent seams never collide on the same ring.
	const sectorLateralSpan = sectorArc * 0.48;
	const seamLateralSpan = sectorArc * 0.44;

	const sectors: RadialSectorLayout[] = orderedDisciplines.map((disc, index) => {
		const centerAngle = START_ANGLE + index * sectorArc;
		return {
			disciplineId: disc.id,
			index,
			centerAngle,
			startAngle: centerAngle - sectorArc / 2,
			endAngle: centerAngle + sectorArc / 2,
			labelX: SECTOR_LABEL_RADIUS * Math.cos(centerAngle),
			labelY: SECTOR_LABEL_RADIUS * Math.sin(centerAngle)
		};
	});

	const sectorsByDisciplineId: Record<string, RadialSectorLayout> = {};
	for (const sector of sectors) {
		sectorsByDisciplineId[sector.disciplineId] = sector;
	}

	const seams: RadialSeamLayout[] = [];
	const seamsById: Record<string, RadialSeamLayout> = {};
	for (const seam of dataset.seams) {
		const leftSector = sectorsByDisciplineId[seam.leftDisciplineId];
		const rightSector = sectorsByDisciplineId[seam.rightDisciplineId];
		if (!leftSector || !rightSector) continue;

		const angle =
			(leftSector.index + 1) % disciplineCount === rightSector.index
				? leftSector.endAngle
				: rightSector.endAngle;

		const layoutSeam: RadialSeamLayout = {
			seam,
			angle,
			markerX: SEAM_MARKER_RADIUS * Math.cos(angle),
			markerY: SEAM_MARKER_RADIUS * Math.sin(angle)
		};
		seams.push(layoutSeam);
		seamsById[seam.id] = layoutSeam;
	}

	// Group nodes strictly by required proficiency and sector/seam (input-order independent).
	const reqValuesSet = new Set<number>(STRATUM_RING_THRESHOLDS);
	const sectorBuckets = new Map<string, KnowledgeNode[]>();
	const seamBuckets = new Map<string, KnowledgeNode[]>();

	// Pre-assign deterministic display radii for pending-design nodes (which have no finalized requirements)
	// by sorting node IDs per sector/seam so the layout stays strictly independent of input array order.
	const pendingPureOffsets = [0, 75, 145, 220, 320, 425, 525, 680, 880];
	const pendingSeamOffsets = [225, 325, 455, 860];
	const pendingPureByKey = new Map<string, KnowledgeNode[]>();
	const pendingSeamByKey = new Map<string, KnowledgeNode[]>();
	for (const node of dataset.nodes) {
		if (!node.pendingDesign || node.disciplineRequirements.length > 0) continue;
		const matchedSeam = findAdjacentSeam(node.disciplineIds, dataset);
		if (matchedSeam && seamsById[matchedSeam.id]) {
			const list = pendingSeamByKey.get(matchedSeam.id);
			if (list) list.push(node);
			else pendingSeamByKey.set(matchedSeam.id, [node]);
		} else {
			const pId = node.disciplineIds[0] ?? orderedDisciplines[0]?.id ?? '';
			const list = pendingPureByKey.get(pId);
			if (list) list.push(node);
			else pendingPureByKey.set(pId, [node]);
		}
	}
	const layoutReqByNodeId = new Map<string, number>();
	for (const list of pendingPureByKey.values()) {
		list.sort((a, b) => a.id.localeCompare(b.id));
		list.forEach((n, idx) =>
			layoutReqByNodeId.set(n.id, pendingPureOffsets[idx % pendingPureOffsets.length])
		);
	}
	for (const list of pendingSeamByKey.values()) {
		list.sort((a, b) => a.id.localeCompare(b.id));
		list.forEach((n, idx) =>
			layoutReqByNodeId.set(n.id, pendingSeamOffsets[idx % pendingSeamOffsets.length])
		);
	}

	for (const node of dataset.nodes) {
		const req = layoutReqByNodeId.get(node.id) ?? getNodeRequiredProficiency(node);
		reqValuesSet.add(req);

		const matchedSeam = findAdjacentSeam(node.disciplineIds, dataset);
		if (matchedSeam && seamsById[matchedSeam.id]) {
			const key = `${req}:${matchedSeam.id}`;
			const list = seamBuckets.get(key);
			if (list) list.push(node);
			else seamBuckets.set(key, [node]);
			continue;
		}

		const primaryId = node.disciplineIds[0] ?? orderedDisciplines[0]?.id ?? '';
		const sector = sectorsByDisciplineId[primaryId] ?? sectors[0];
		const key = `${req}:${sector.index}`;
		const list = sectorBuckets.get(key);
		if (list) list.push(node);
		else sectorBuckets.set(key, [node]);
	}

	// Compute one exact, monotonic progression radius per distinct proficiency requirement.
	// If multiple nodes share a requirement in any sector/seam, expand that ring's radius
	// uniformly across the entire wheel so every node at that requirement stays side by side
	// on the exact same circle without radial staggering.
	const sortedReqs = Array.from(reqValuesSet).sort((a, b) => a - b);
	const ringRadiusByReq = new Map<number, number>();
	let prevReq = 0;
	let prevRadius = MIN_NODE_RADIUS;

	for (let i = 0; i < sortedReqs.length; i++) {
		const req = sortedReqs[i];
		let ringR =
			i === 0
				? radiusForProficiency(req)
				: Math.max(
						radiusForProficiency(req),
						prevRadius + (req - prevReq) * PROFICIENCY_RADIUS_PER_POINT
					);

		for (const sector of sectors) {
			const count = sectorBuckets.get(`${req}:${sector.index}`)?.length ?? 0;
			if (count > 1) {
				const requiredR = ((count - 1) * MIN_LATERAL_CHORD) / (sectorLateralSpan * 0.96);
				if (requiredR > ringR) ringR = requiredR;
			}
		}

		for (const seamLayout of seams) {
			const count = seamBuckets.get(`${req}:${seamLayout.seam.id}`)?.length ?? 0;
			if (count > 1) {
				const requiredR = ((count - 1) * MIN_LATERAL_CHORD) / (seamLateralSpan * 0.96);
				if (requiredR > ringR) ringR = requiredR;
			}
		}

		ringRadiusByReq.set(req, ringR);
		prevReq = req;
		prevRadius = ringR;
	}

	const nodesById: Record<string, RadialNodeLayout> = {};
	const nodes: RadialNodeLayout[] = [];
	const maxPull = sectorLateralSpan * 0.2;

	for (const req of sortedReqs) {
		const ringRadius = ringRadiusByReq.get(req) ?? radiusForProficiency(req);
		const stratum = getStratumForProficiency(req);
		const lateralStep = 2 * Math.asin(Math.min(0.99, MIN_LATERAL_CHORD / (2 * ringRadius)));

		// 1. Pure / primary-sector nodes (side by side on `ringRadius`)
		for (const sector of sectors) {
			const group = sectorBuckets.get(`${req}:${sector.index}`);
			if (!group || group.length === 0) continue;

			const withAffinity = group.map((node) => {
				const pullTargets: number[] = [];
				for (const prereqId of node.prerequisiteNodeIds) {
					const placed = nodesById[prereqId];
					if (placed) {
						pullTargets.push(normalizeAngle(placed.angle - sector.centerAngle));
					}
				}
				for (const secondaryId of node.disciplineIds.slice(1)) {
					const secSector = sectorsByDisciplineId[secondaryId];
					if (secSector) {
						pullTargets.push(normalizeAngle(secSector.centerAngle - sector.centerAngle));
					}
				}
				const affinity =
					pullTargets.length > 0
						? pullTargets.reduce((sum, delta) => sum + delta, 0) / pullTargets.length
						: 0;
				return { node, affinity, hasSecondary: node.disciplineIds.length > 1 };
			});

			withAffinity.sort((a, b) => {
				if (a.affinity !== b.affinity) return a.affinity - b.affinity;
				return a.node.id.localeCompare(b.node.id);
			});

			const count = withAffinity.length;
			for (let idx = 0; idx < count; idx++) {
				const { node, affinity, hasSecondary } = withAffinity[idx];
				let angle = sector.centerAngle;

				if (count === 1) {
					if (hasSecondary) {
						angle += clamp(affinity * 0.2, -maxPull, maxPull);
					}
				} else {
					const totalSpan = (count - 1) * lateralStep;
					angle = sector.centerAngle - totalSpan / 2 + idx * lateralStep;
				}

				const layoutNode: RadialNodeLayout = {
					nodeId: node.id,
					primaryDisciplineId: sector.disciplineId,
					sectorIndex: sector.index,
					seamId: null,
					requiredProficiency: req,
					stratum,
					radius: ringRadius,
					angle,
					x: ringRadius * Math.cos(angle),
					y: ringRadius * Math.sin(angle),
					isHybrid: node.disciplineIds.length > 1
				};

				nodesById[node.id] = layoutNode;
				nodes.push(layoutNode);
			}
		}

		// 2. Convergent adjacent-seam nodes (side by side on the EXACT same `ringRadius`)
		for (const seamLayout of seams) {
			const group = seamBuckets.get(`${req}:${seamLayout.seam.id}`);
			if (!group || group.length === 0) continue;

			const withAffinity = group.map((node) => {
				const pullTargets: number[] = [];
				for (const prereqId of node.prerequisiteNodeIds) {
					const placed = nodesById[prereqId];
					if (placed) {
						pullTargets.push(normalizeAngle(placed.angle - seamLayout.angle));
					}
				}
				const affinity =
					pullTargets.length > 0
						? pullTargets.reduce((sum, delta) => sum + delta, 0) / pullTargets.length
						: 0;
				return { node, affinity };
			});

			withAffinity.sort((a, b) => {
				if (a.affinity !== b.affinity) return a.affinity - b.affinity;
				return a.node.id.localeCompare(b.node.id);
			});

			const count = withAffinity.length;
			for (let idx = 0; idx < count; idx++) {
				const { node } = withAffinity[idx];
				const primaryId = node.disciplineIds[0] ?? seamLayout.seam.leftDisciplineId;
				const primarySector = sectorsByDisciplineId[primaryId] ?? sectors[0];
				const totalSpan = count > 1 ? (count - 1) * lateralStep : 0;
				const angle =
					count > 1 ? seamLayout.angle - totalSpan / 2 + idx * lateralStep : seamLayout.angle;

				const layoutNode: RadialNodeLayout = {
					nodeId: node.id,
					primaryDisciplineId: primarySector.disciplineId,
					sectorIndex: primarySector.index,
					seamId: seamLayout.seam.id,
					requiredProficiency: req,
					stratum,
					radius: ringRadius,
					angle,
					x: ringRadius * Math.cos(angle),
					y: ringRadius * Math.sin(angle),
					isHybrid: true
				};

				nodesById[node.id] = layoutNode;
				nodes.push(layoutNode);
			}
		}
	}

	let farthestRadius = ringRadiusByReq.get(900) ?? radiusForProficiency(900);
	for (const n of nodes) {
		if (n.radius > farthestRadius) farthestRadius = n.radius;
	}
	const outerRadius = Math.max(farthestRadius + 150, 3455);
	const triadArcRadius = outerRadius + 46;
	const triadLabelRadius = outerRadius + 84;

	const stratumRings: RadialStratumRing[] = STRATUM_RING_THRESHOLDS.map((proficiency) => ({
		stratum: getStratumForProficiency(proficiency),
		proficiency,
		radius: ringRadiusByReq.get(proficiency) ?? radiusForProficiency(proficiency)
	}));

	const triads: RadialTriadLayout[] = dataset.triads
		.map((triad) => {
			const triadSectors = triad.disciplineIds
				.map((id) => sectorsByDisciplineId[id])
				.filter((s): s is RadialSectorLayout => Boolean(s));
			if (triadSectors.length === 0) return null;

			const first = triadSectors[0];
			const last = triadSectors[triadSectors.length - 1];
			const startAngle = first.startAngle;
			let endAngle = last.endAngle;
			if (endAngle <= startAngle) {
				endAngle += Math.PI * 2;
			}
			const midAngle = (startAngle + endAngle) / 2;
			return {
				triad,
				startAngle,
				endAngle,
				midAngle,
				arcRadius: triadArcRadius,
				labelX: triadLabelRadius * Math.cos(midAngle),
				labelY: triadLabelRadius * Math.sin(midAngle)
			};
		})
		.filter((t): t is RadialTriadLayout => Boolean(t));

	const padding = 210;
	const minX = -outerRadius - padding;
	const minY = -outerRadius - padding;
	const maxX = outerRadius + padding;
	const maxY = outerRadius + padding;

	return {
		sectors,
		sectorsByDisciplineId,
		seams,
		seamsById,
		triads,
		stratumRings,
		nodes,
		nodesById,
		outerRadius,
		bounds: {
			minX,
			minY,
			maxX,
			maxY,
			width: maxX - minX,
			height: maxY - minY
		}
	};
}

export function isCrossDisciplineConnection(from: RadialNodeLayout, to: RadialNodeLayout): boolean {
	return from.sectorIndex !== to.sectorIndex || from.seamId !== to.seamId;
}

/**
 * Generates an SVG cubic Bézier path between two radially placed nodes.
 * Cross-discipline links and same-ring lateral links curve along an orbital arc
 * outside the inner discipline ring so they never cut through hubs or plaques.
 */
export function buildRadialEdgePath(
	from: RadialNodeLayout,
	to: RadialNodeLayout,
	isCrossDiscipline: boolean
): string {
	const sameRing = Math.abs(to.radius - from.radius) < 1e-3;
	if (!isCrossDiscipline && !sameRing) {
		const dr = to.radius - from.radius;
		const startTrim = trimBoxDistance(
			Math.cos(from.angle),
			Math.sin(from.angle),
			RADIAL_NODE_WIDTH / 2,
			RADIAL_NODE_HEIGHT / 2
		);
		const endTrim =
			trimBoxDistance(
				Math.cos(to.angle),
				Math.sin(to.angle),
				RADIAL_NODE_WIDTH / 2,
				RADIAL_NODE_HEIGHT / 2
			) + 6;

		const sign = dr >= 0 ? 1 : -1;
		const sx = from.x + Math.cos(from.angle) * startTrim * sign;
		const sy = from.y + Math.sin(from.angle) * startTrim * sign;
		const ex = to.x - Math.cos(to.angle) * endTrim * sign;
		const ey = to.y - Math.sin(to.angle) * endTrim * sign;

		const c1r = from.radius + dr * 0.42;
		const c2r = to.radius - dr * 0.42;
		const c1x = c1r * Math.cos(from.angle);
		const c1y = c1r * Math.sin(from.angle);
		const c2x = c2r * Math.cos(to.angle);
		const c2y = c2r * Math.sin(to.angle);

		return `M ${sx} ${sy} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${ex} ${ey}`;
	}

	const dTheta = normalizeAngle(to.angle - from.angle);
	const absTheta = Math.abs(dTheta);
	const avgRadius = (from.radius + to.radius) / 2;
	const outwardBow = sameRing ? 58 : absTheta > Math.PI * 0.45 ? 110 : 42;
	const arcRadius = Math.max(CROSS_EDGE_MIN_RADIUS, avgRadius + outwardBow);

	const c1Angle = from.angle + dTheta * 0.34;
	const c2Angle = to.angle - dTheta * 0.34;
	const c1x = arcRadius * Math.cos(c1Angle);
	const c1y = arcRadius * Math.sin(c1Angle);
	const c2x = arcRadius * Math.cos(c2Angle);
	const c2y = arcRadius * Math.sin(c2Angle);

	const outDir = unitVector(c1x - from.x, c1y - from.y);
	const inDir = unitVector(to.x - c2x, to.y - c2y);

	const startTrim = trimBoxDistance(
		outDir.x,
		outDir.y,
		RADIAL_NODE_WIDTH / 2,
		RADIAL_NODE_HEIGHT / 2
	);
	const endTrim =
		trimBoxDistance(inDir.x, inDir.y, RADIAL_NODE_WIDTH / 2, RADIAL_NODE_HEIGHT / 2) + 6;

	const sx = from.x + outDir.x * startTrim;
	const sy = from.y + outDir.y * startTrim;
	const ex = to.x - inDir.x * endTrim;
	const ey = to.y - inDir.y * endTrim;

	return `M ${sx} ${sy} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${ex} ${ey}`;
}

/** Computes viewport bounds enclosing the hub rim, discipline plaque, sector nodes, and bordering seams. */
export function computeSectorFocusBounds(
	disciplineId: string,
	layout: RadialGraphLayout,
	padding = 160
): GraphBounds {
	const sector = layout.sectorsByDisciplineId[disciplineId];
	if (!sector) return layout.bounds;

	let minX = Math.min(sector.labelX, 0);
	let maxX = Math.max(sector.labelX, 0);
	let minY = Math.min(sector.labelY, 0);
	let maxY = Math.max(sector.labelY, 0);

	let matchedNodes = 0;
	for (const node of layout.nodes) {
		const seam = node.seamId ? layout.seamsById[node.seamId]?.seam : null;
		const touchesSeam =
			seam && (seam.leftDisciplineId === disciplineId || seam.rightDisciplineId === disciplineId);
		if (node.primaryDisciplineId !== disciplineId && !touchesSeam) continue;
		matchedNodes++;
		if (node.x < minX) minX = node.x;
		if (node.x > maxX) maxX = node.x;
		if (node.y < minY) minY = node.y;
		if (node.y > maxY) maxY = node.y;
	}

	if (matchedNodes === 0) {
		for (const angle of [sector.startAngle, sector.centerAngle, sector.endAngle]) {
			const ox = layout.outerRadius * Math.cos(angle);
			const oy = layout.outerRadius * Math.sin(angle);
			if (ox < minX) minX = ox;
			if (ox > maxX) maxX = ox;
			if (oy < minY) minY = oy;
			if (oy > maxY) maxY = oy;
		}
	}

	minX -= padding;
	minY -= padding;
	maxX += padding;
	maxY += padding;

	return {
		minX,
		minY,
		maxX,
		maxY,
		width: maxX - minX,
		height: maxY - minY
	};
}

/** Generates an SVG annular wedge path highlighting one radial discipline sector. */
export function buildSectorWedgePath(
	startAngle: number,
	endAngle: number,
	innerR: number,
	outerR: number
): string {
	const x1 = outerR * Math.cos(startAngle);
	const y1 = outerR * Math.sin(startAngle);
	const x2 = outerR * Math.cos(endAngle);
	const y2 = outerR * Math.sin(endAngle);
	const x3 = innerR * Math.cos(endAngle);
	const y3 = innerR * Math.sin(endAngle);
	const x4 = innerR * Math.cos(startAngle);
	const y4 = innerR * Math.sin(startAngle);
	const largeArc = endAngle - startAngle > Math.PI ? 1 : 0;

	return [
		`M ${x1} ${y1}`,
		`A ${outerR} ${outerR} 0 ${largeArc} 1 ${x2} ${y2}`,
		`L ${x3} ${y3}`,
		`A ${innerR} ${innerR} 0 ${largeArc} 0 ${x4} ${y4}`,
		'Z'
	].join(' ');
}

/** Generates a single circular arc SVG path used by the closed ring and outer triad brackets. */
export function buildArcPath(startAngle: number, endAngle: number, radius: number): string {
	const x1 = radius * Math.cos(startAngle);
	const y1 = radius * Math.sin(startAngle);
	const x2 = radius * Math.cos(endAngle);
	const y2 = radius * Math.sin(endAngle);
	const largeArc = endAngle - startAngle > Math.PI ? 1 : 0;
	return `M ${x1} ${y1} A ${radius} ${radius} 0 ${largeArc} 1 ${x2} ${y2}`;
}

function clamp(value: number, min: number, max: number): number {
	return Math.max(min, Math.min(max, value));
}

function unitVector(dx: number, dy: number): { x: number; y: number } {
	const len = Math.hypot(dx, dy) || 1;
	return { x: dx / len, y: dy / len };
}

function trimBoxDistance(ux: number, uy: number, halfW: number, halfH: number): number {
	const tx = Math.abs(ux) > 1e-6 ? halfW / Math.abs(ux) : Infinity;
	const ty = Math.abs(uy) > 1e-6 ? halfH / Math.abs(uy) : Infinity;
	return Math.min(tx, ty);
}
