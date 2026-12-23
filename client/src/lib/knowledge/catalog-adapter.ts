import type { ProgressionCatalogSnapshot } from '#lib/protocol/index.ts';
import type {
	DisciplinePresentation,
	DisciplineSigil,
	KnowledgeConnection,
	KnowledgeGraphDataset,
	KnowledgeNode,
	Stratum,
	TechniqueReference,
	TechniqueSlotKind
} from './types';

const DISCIPLINE_STYLE: Record<string, { color: string; sigil: DisciplineSigil }> = {
	heavy_arms: { color: '#b56045', sigil: 'axe' },
	blades: { color: '#c48a47', sigil: 'blade' },
	stealth: { color: '#78718a', sigil: 'stealth' },
	marksmanship: { color: '#7b9a62', sigil: 'bow' },
	wildcraft: { color: '#5d8d6e', sigil: 'leaf' },
	artifice: { color: '#b58c56', sigil: 'anvil' },
	arcana: { color: '#8d74a8', sigil: 'rune' },
	restoration: { color: '#c9a659', sigil: 'restoration' },
	unarmed: { color: '#a85c52', sigil: 'unarmed' }
};

export function catalogSnapshotToDataset(
	snapshot: ProgressionCatalogSnapshot
): KnowledgeGraphDataset {
	const disciplines: DisciplinePresentation[] = snapshot.disciplines.map((d) => {
		const style = DISCIPLINE_STYLE[d.id] ?? { color: '#b58c56', sigil: 'rune' as DisciplineSigil };
		return {
			id: d.id,
			name: d.name,
			description: d.description,
			leftId: d.left_id,
			rightId: d.right_id,
			accentColor: style.color,
			sigil: style.sigil
		};
	});

	const seams = snapshot.seams.map((s) => ({
		id: s.id,
		leftDisciplineId: s.left_id,
		rightDisciplineId: s.right_id,
		archetypeName: s.archetype_name,
		theme: s.theme
	}));

	const nodes: KnowledgeNode[] = snapshot.nodes.map((n) => ({
		id: n.id,
		name: n.name,
		shortSummary: n.short_summary,
		description: n.description,
		stratum: n.stratum as Stratum,
		isPassive: n.is_passive,
		pendingDesign: n.pending_design,
		disciplineIds: n.discipline_ids,
		disciplineRequirements: n.discipline_requirements.map((r) => ({
			disciplineId: r.discipline_id,
			minProficiency: r.min_proficiency
		})),
		prerequisiteNodeIds: n.prerequisite_node_ids,
		relatedNodeIds: n.related_node_ids,
		techniqueIds: n.technique_ids,
		position: { x: 0, y: 0 }
	}));

	const connections: KnowledgeConnection[] = [];
	for (const node of nodes) {
		for (const fromId of node.prerequisiteNodeIds) {
			connections.push({
				id: `${fromId}__${node.id}`,
				fromNodeId: fromId,
				toNodeId: node.id,
				isPrerequisite: true
			});
		}
		for (const relId of node.relatedNodeIds ?? []) {
			connections.push({
				id: `rel__${relId}__${node.id}`,
				fromNodeId: relId,
				toNodeId: node.id,
				isPrerequisite: false
			});
		}
	}

	const techniques: Record<string, TechniqueReference> = {};
	for (const t of snapshot.techniques) {
		techniques[t.id] = {
			id: t.id,
			name: t.name,
			description: t.description,
			disciplineIds: t.discipline_ids,
			proficiencyRequirements: t.discipline_requirements.map((r) => ({
				disciplineId: r.discipline_id,
				minProficiency: r.min_proficiency
			})),
			slotKind: t.lifecycle as TechniqueSlotKind,
			resource: t.resource,
			globalCost: t.global_cost,
			disciplineAllocations: t.discipline_allocations.map((a) => ({
				disciplineId: a.discipline_id,
				amount: a.amount
			})),
			requiredWeaponDisciplines: t.required_weapon_disciplines,
			effectDefined: t.effect_defined
		};
	}

	return {
		isMockData: false,
		disciplines,
		triads: [],
		seams,
		nodes,
		connections,
		techniques
	};
}
