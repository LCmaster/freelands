import type { ProgressionCatalogSnapshot } from '#lib/protocol/index.ts';
import type { DisciplinePresentation, DisciplineSigil, KnowledgeGraphDataset } from './types';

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

	return {
		isMockData: false,
		disciplines,
		triads: [],
		seams,
		nodes: [],
		connections: [],
		techniques: {}
	};
}
