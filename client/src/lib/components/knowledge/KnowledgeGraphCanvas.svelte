<script lang="ts">
	import DisciplineSigilSvg from './DisciplineSigilSvg.svelte';
	import {
		formatProficiency,
		formatStratumLabel,
		getStratumForProficiency
	} from '#lib/knowledge/evaluation.ts';
	import {
		buildArcPath,
		buildRadialEdgePath,
		buildSectorWedgePath,
		HUB_RADIUS,
		isCrossDisciplineConnection,
		RADIAL_NODE_HEIGHT,
		RADIAL_NODE_WIDTH,
		SECTOR_LABEL_RADIUS,
		type RadialGraphLayout
	} from '#lib/knowledge/radial-layout.ts';
	import type {
		DisciplinePresentation,
		EvaluatedKnowledgeNode,
		KnowledgeConnection,
		KnowledgeNode,
		Stratum
	} from '#lib/knowledge/types.ts';

	interface Props {
		nodes: KnowledgeNode[];
		connections: KnowledgeConnection[];
		layout: RadialGraphLayout;
		disciplinesById: Record<string, DisciplinePresentation>;
		evaluatedNodes: Record<string, EvaluatedKnowledgeNode>;
		proficiencies: Record<string, number>;
		highestStratum: Stratum;
		globalCapacity: number;
		selectedNodeId: string;
		hoveredNodeId: string | null;
		connectedNodeIds: Set<string>;
		disciplineFilterId: string | null;
		panX: number;
		panY: number;
		zoom: number;
		onPanBy: (dx: number, dy: number) => void;
		onZoomAtPoint: (factor: number, x: number, y: number) => void;
		onZoomIn: (width: number, height: number) => void;
		onZoomOut: (width: number, height: number) => void;
		onInitViewport: (width: number, height: number) => void;
		onFit: (width: number, height: number) => void;
		onSelectNode: (nodeId: string) => void;
		onSelectSector: (disciplineId: string, width: number, height: number) => void;
		onResetHub: (width: number, height: number) => void;
		onHoverNode: (nodeId: string | null) => void;
		onResize?: (width: number, height: number) => void;
	}

	let {
		nodes,
		connections,
		layout,
		disciplinesById,
		evaluatedNodes,
		proficiencies,
		highestStratum,
		globalCapacity,
		selectedNodeId,
		hoveredNodeId,
		connectedNodeIds,
		disciplineFilterId,
		panX,
		panY,
		zoom,
		onPanBy,
		onZoomAtPoint,
		onZoomIn,
		onZoomOut,
		onInitViewport,
		onFit,
		onSelectNode,
		onSelectSector,
		onResetHub,
		onHoverNode,
		onResize
	}: Props = $props();

	const HALF_W = RADIAL_NODE_WIDTH / 2;
	const HALF_H = RADIAL_NODE_HEIGHT / 2;
	const SECTOR_PLAQUE_W = 158;
	const SECTOR_PLAQUE_H = 46;

	let containerEl: HTMLDivElement | undefined = $state();
	let viewportWidth = $state(0);
	let viewportHeight = $state(0);
	let initialFitDone = false;

	let isDragging = $state(false);
	let dragPointerId = -1;
	let lastPointerX = 0;
	let lastPointerY = 0;
	let dragMoved = false;

	$effect(() => {
		const el = containerEl;
		if (!el) return;
		const updateSize = () => {
			const rect = el.getBoundingClientRect();
			const w = Math.max(0, Math.round(rect.width));
			const h = Math.max(0, Math.round(rect.height));
			if (w === viewportWidth && h === viewportHeight) return;
			viewportWidth = w;
			viewportHeight = h;
			onResize?.(w, h);
			if (!initialFitDone && w > 0 && h > 0) {
				initialFitDone = true;
				onInitViewport(w, h);
			}
		};
		updateSize();
		const observer = new ResizeObserver(updateSize);
		observer.observe(el);
		return () => observer.disconnect();
	});

	let nodesById = $derived.by(() => {
		const map: Record<string, KnowledgeNode> = {};
		for (const node of nodes) {
			map[node.id] = node;
		}
		return map;
	});

	let activeFocusId = $derived(hoveredNodeId ?? selectedNodeId);
	let selectedNodeSeamId = $derived(
		activeFocusId ? (layout.nodesById[activeFocusId]?.seamId ?? null) : null
	);
	let activeSector = $derived(
		disciplineFilterId ? (layout.sectorsByDisciplineId[disciplineFilterId] ?? null) : null
	);

	function handlePointerDown(event: PointerEvent) {
		if (event.button !== 0 && event.button !== 1) return;
		const target = event.target as Element | null;
		if (target?.closest('[data-node-id], [data-sector-id], [data-atlas-hub]')) return;
		isDragging = true;
		dragMoved = false;
		dragPointerId = event.pointerId;
		lastPointerX = event.clientX;
		lastPointerY = event.clientY;
		containerEl?.setPointerCapture(event.pointerId);
	}

	function handlePointerMove(event: PointerEvent) {
		if (!isDragging || event.pointerId !== dragPointerId) return;
		const dx = event.clientX - lastPointerX;
		const dy = event.clientY - lastPointerY;
		if (Math.abs(dx) > 1 || Math.abs(dy) > 1) {
			dragMoved = true;
		}
		lastPointerX = event.clientX;
		lastPointerY = event.clientY;
		onPanBy(dx, dy);
	}

	function handlePointerUp(event: PointerEvent) {
		if (!isDragging || event.pointerId !== dragPointerId) return;
		isDragging = false;
		dragPointerId = -1;
		containerEl?.releasePointerCapture(event.pointerId);
	}

	function handleWheel(event: WheelEvent) {
		event.preventDefault();
		event.stopPropagation();
		if (!containerEl) return;
		const rect = containerEl.getBoundingClientRect();
		const localX = event.clientX - rect.left;
		const localY = event.clientY - rect.top;
		const factor = event.deltaY < 0 ? 1.12 : 1 / 1.12;
		onZoomAtPoint(factor, localX, localY);
	}

	function handleKeyActivate(event: KeyboardEvent, action: () => void) {
		if (event.key === 'Enter' || event.key === ' ') {
			event.preventDefault();
			event.stopPropagation();
			action();
		}
	}

	function wrapNodeTitle(name: string): string[] {
		const words = name.split(' ');
		const lines: string[] = [];
		let current = '';
		for (const word of words) {
			const candidate = current ? `${current} ${word}` : word;
			if (candidate.length <= 16 || !current) {
				current = candidate;
			} else {
				lines.push(current);
				current = word;
			}
		}
		if (current) lines.push(current);
		return lines.slice(0, 2);
	}

	function nodeMatchesDiscipline(node: KnowledgeNode): boolean {
		if (!disciplineFilterId) return true;
		return node.disciplineIds.includes(disciplineFilterId);
	}

	const compassTicks = Array.from({ length: 36 }, (_, i) => i * 10);
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
	bind:this={containerEl}
	onpointerdown={handlePointerDown}
	onpointermove={handlePointerMove}
	onpointerup={handlePointerUp}
	onpointercancel={handlePointerUp}
	onwheel={handleWheel}
	ondblclick={(event) => {
		const target = event.target as Element | null;
		if (!target?.closest('[data-node-id], [data-sector-id], [data-atlas-hub]') && !dragMoved) {
			onFit(viewportWidth, viewportHeight);
		}
	}}
	class="relative h-full min-h-[380px] w-full overflow-hidden border border-[#5a4731] bg-[#14100c] select-none {isDragging
		? 'cursor-grabbing'
		: 'cursor-grab'}"
	style="background-image:
		radial-gradient(circle at center, rgba(64, 46, 26, 0.34) 0%, rgba(12, 9, 7, 0.96) 76%),
		linear-gradient(rgba(168, 134, 82, 0.045) 1px, transparent 1px),
		linear-gradient(90deg, rgba(168, 134, 82, 0.045) 1px, transparent 1px);
		background-size: 100% 100%, 56px 56px, 56px 56px;"
>
	<svg class="h-full w-full" role="region" aria-label="Radial Knowledge Atlas wheel">
		<defs>
			<marker
				id="ka-arrow-met"
				viewBox="0 0 10 10"
				refX="8.5"
				refY="5"
				markerWidth="6"
				markerHeight="6"
				orient="auto-start-reverse"
			>
				<path d="M 0 1 L 10 5 L 0 9 z" fill="#b7924f" />
			</marker>
			<marker
				id="ka-arrow-unmet"
				viewBox="0 0 10 10"
				refX="8.5"
				refY="5"
				markerWidth="5.5"
				markerHeight="5.5"
				orient="auto-start-reverse"
			>
				<path d="M 0 1 L 10 5 L 0 9 z" fill="#5e554b" />
			</marker>
			<marker
				id="ka-arrow-cross"
				viewBox="0 0 10 10"
				refX="8.5"
				refY="5"
				markerWidth="6"
				markerHeight="6"
				orient="auto-start-reverse"
			>
				<path d="M 0 1 L 10 5 L 0 9 z" fill="#a87c49" />
			</marker>
			<marker
				id="ka-arrow-focus"
				viewBox="0 0 10 10"
				refX="8.5"
				refY="5"
				markerWidth="7"
				markerHeight="7"
				orient="auto-start-reverse"
			>
				<path d="M 0 1 L 10 5 L 0 9 z" fill="#f7d57e" />
			</marker>
			<radialGradient id="ka-hub-grad" cx="50%" cy="42%" r="60%">
				<stop offset="0%" stop-color="#3c2b1a" />
				<stop offset="68%" stop-color="#1e150e" />
				<stop offset="100%" stop-color="#100c08" />
			</radialGradient>
			<filter id="ka-glow-available" x="-30%" y="-30%" width="160%" height="160%">
				<feDropShadow dx="0" dy="0" stdDeviation="4.5" flood-color="#e2b454" flood-opacity="0.45" />
			</filter>
			<filter id="ka-glow-selected" x="-35%" y="-35%" width="170%" height="170%">
				<feDropShadow dx="0" dy="0" stdDeviation="7" flood-color="#f5d17a" flood-opacity="0.72" />
			</filter>
		</defs>

		<g transform={`translate(${panX}, ${panY}) scale(${zoom})`}>
			<!-- 1. Radial Astrolabe Rings, Closed Discipline Ring & Triad Zones -->
			<g pointer-events="none">
				<!-- Outer brass wheel rim with degree ticks -->
				<circle
					cx="0"
					cy="0"
					r={layout.outerRadius}
					fill="none"
					stroke="#6e5633"
					stroke-width="2"
				/>
				<circle
					cx="0"
					cy="0"
					r={layout.outerRadius - 12}
					fill="none"
					stroke="#4a3a24"
					stroke-width="1"
					stroke-dasharray="6 6"
				/>
				{#each compassTicks as deg (deg)}
					{@const rad = (deg * Math.PI) / 180}
					{@const major = deg % 30 === 0}
					<line
						x1={(layout.outerRadius - (major ? 18 : 10)) * Math.cos(rad)}
						y1={(layout.outerRadius - (major ? 18 : 10)) * Math.sin(rad)}
						x2={layout.outerRadius * Math.cos(rad)}
						y2={layout.outerRadius * Math.sin(rad)}
						stroke={major ? '#9e7d47' : '#4f3f29'}
						stroke-width={major ? 1.5 : 1}
					/>
				{/each}

				<!-- Subtle outer thematic triad arcs (non-breaking continuous groupings) -->
				{#each layout.triads as triadLayout (triadLayout.triad.id)}
					<path
						d={buildArcPath(
							triadLayout.startAngle + 0.03,
							triadLayout.endAngle - 0.03,
							triadLayout.arcRadius
						)}
						fill="none"
						stroke={triadLayout.triad.accentColor}
						stroke-width="3"
						stroke-linecap="round"
						opacity="0.62"
					/>
					<text
						x={triadLayout.labelX}
						y={triadLayout.labelY}
						text-anchor="middle"
						dominant-baseline="middle"
						fill={triadLayout.triad.accentColor}
						font-family="Cinzel, Georgia, serif"
						font-size="22"
						font-weight="700"
						letter-spacing="0.16em"
						opacity="0.82"
					>
						{triadLayout.triad.name.toUpperCase()}
					</text>
				{/each}

				<!-- Stratum boundary rings determined by proficiency requirements (0, 200, 400, 600, 800) -->
				{#each layout.stratumRings as ring, idx (ring.stratum)}
					<circle
						cx="0"
						cy="0"
						r={ring.radius}
						fill="none"
						stroke={idx === 0 ? '#685031' : '#4a3a26'}
						stroke-width={idx === 0 ? 1.4 : 1.1}
						stroke-dasharray={idx === 0 ? '4 4' : '3 7'}
						opacity="0.72"
					/>
					<text
						x="0"
						y={-ring.radius + 14}
						text-anchor="middle"
						fill="#9e875d"
						font-family="Cinzel, Georgia, serif"
						font-size="11"
						font-weight="600"
						letter-spacing="0.14em"
						opacity="0.78"
					>
						{formatStratumLabel(ring.stratum).toUpperCase()} · {formatProficiency(ring.proficiency)}
					</text>
				{/each}

				<!-- Continuous closed discipline ring linking all 9 adjacent sectors (incl. Restoration <-> Heavy Arms) -->
				<circle
					cx="0"
					cy="0"
					r={SECTOR_LABEL_RADIUS}
					fill="none"
					stroke="#9e7a3f"
					stroke-width="2"
					opacity="0.75"
				/>

				<!-- Highlighted active discipline sector wedge -->
				{#if activeSector}
					{@const activeDisc = disciplinesById[activeSector.disciplineId]}
					<path
						d={buildSectorWedgePath(
							activeSector.startAngle,
							activeSector.endAngle,
							HUB_RADIUS + 4,
							layout.outerRadius - 4
						)}
						fill={activeDisc?.accentColor ?? '#c48a47'}
						fill-opacity="0.11"
						stroke={activeDisc?.accentColor ?? '#d4ab62'}
						stroke-opacity="0.55"
						stroke-width="1.5"
					/>
				{/if}

				<!-- Nine sector divider rays (adjacent seam borders) -->
				{#each layout.sectors as sector (sector.disciplineId)}
					<line
						x1={HUB_RADIUS * Math.cos(sector.startAngle)}
						y1={HUB_RADIUS * Math.sin(sector.startAngle)}
						x2={layout.outerRadius * Math.cos(sector.startAngle)}
						y2={layout.outerRadius * Math.sin(sector.startAngle)}
						stroke="#4f3e29"
						stroke-width="1"
						opacity="0.58"
					/>
				{/each}
			</g>

			<!-- Subtle Adjacent Seam Diamond Markers -->
			<g>
				{#each layout.seams as seamLayout (seamLayout.seam.id)}
					{@const seam = seamLayout.seam}
					{@const seamActive =
						selectedNodeSeamId === seam.id ||
						disciplineFilterId === seam.leftDisciplineId ||
						disciplineFilterId === seam.rightDisciplineId}
					<g
						data-seam-id={seam.id}
						transform={`translate(${seamLayout.markerX}, ${seamLayout.markerY})`}
						opacity={seamActive ? 1 : 0.62}
					>
						<title>
							{seam.archetypeName} ({disciplinesById[seam.leftDisciplineId]?.name ??
								seam.leftDisciplineId} + {disciplinesById[seam.rightDisciplineId]?.name ??
								seam.rightDisciplineId}) — {seam.theme}
						</title>
						<polygon
							points="0,-9 9,0 0,9 -9,0"
							fill={seamActive ? '#4b3518' : '#201912'}
							stroke={seamActive ? '#f5cf7b' : '#8e6d39'}
							stroke-width={seamActive ? 1.8 : 1.2}
						/>
						<circle cx="0" cy="0" r="2" fill={seamActive ? '#f9e1a0' : '#b28d4f'} />
					</g>
				{/each}
			</g>

			<!-- 2. Connections Layer (intra-sector radial curves + cross-discipline orbital arcs) -->
			<g pointer-events="none">
				{#each connections as conn (conn.id)}
					{@const fromNode = nodesById[conn.fromNodeId]}
					{@const toNode = nodesById[conn.toNodeId]}
					{@const fromLayout = layout.nodesById[conn.fromNodeId]}
					{@const toLayout = layout.nodesById[conn.toNodeId]}
					{#if fromNode && toNode && fromLayout && toLayout}
						{@const fromEval = evaluatedNodes[fromNode.id]}
						{@const isPrereqMet = fromEval?.state === 'discovered'}
						{@const isCross = isCrossDisciplineConnection(fromLayout, toLayout)}
						{@const isFocusedEdge =
							activeFocusId === conn.fromNodeId || activeFocusId === conn.toNodeId}
						{@const touchesFilter =
							!disciplineFilterId ||
							nodeMatchesDiscipline(fromNode) ||
							nodeMatchesDiscipline(toNode)}
						{@const edgePath = buildRadialEdgePath(fromLayout, toLayout, isCross)}
						{@const edgeOpacity = isFocusedEdge
							? 1
							: !touchesFilter
								? 0.1
								: isCross
									? disciplineFilterId
										? 0.72
										: 0.36
									: isPrereqMet
										? 0.78
										: 0.56}
						<g opacity={edgeOpacity}>
							{#if isCross}
								<path
									d={edgePath}
									fill="none"
									stroke={isFocusedEdge ? '#3c2910' : '#0f0b07'}
									stroke-width={isFocusedEdge ? 6.5 : 4.2}
									stroke-linecap="round"
								/>
							{/if}
							<path
								d={edgePath}
								fill="none"
								stroke={isFocusedEdge
									? '#f7d57e'
									: isCross
										? '#b2834f'
										: isPrereqMet
											? '#c09850'
											: '#665b50'}
								stroke-width={isFocusedEdge ? 2.7 : isCross ? 1.65 : isPrereqMet ? 2.1 : 1.5}
								stroke-dasharray={isFocusedEdge && isCross
									? '9 4'
									: isCross
										? '3 5'
										: isPrereqMet
											? undefined
											: '7 5'}
								marker-end={isFocusedEdge
									? 'url(#ka-arrow-focus)'
									: isCross
										? 'url(#ka-arrow-cross)'
										: isPrereqMet
											? 'url(#ka-arrow-met)'
											: 'url(#ka-arrow-unmet)'}
							/>
						</g>
					{/if}
				{/each}
			</g>

			<!-- 3. Knowledge Nodes Layer -->
			{#each nodes as node (node.id)}
				{@const evalNode = evaluatedNodes[node.id]}
				{@const nodeLayout = layout.nodesById[node.id]}
				{#if evalNode && nodeLayout}
					{@const isSelected = selectedNodeId === node.id}
					{@const isConnected = connectedNodeIds.has(node.id)}
					{@const matchesFilter = nodeMatchesDiscipline(node)}
					{@const lines = wrapNodeTitle(node.name)}
					{@const primaryDiscipline = disciplinesById[node.disciplineIds[0]]}
					{@const isDiscovered = evalNode.state === 'discovered'}
					{@const isAvailable = evalNode.state === 'available'}
					{@const isLocked = evalNode.state === 'locked'}
					{@const isPending = evalNode.state === 'pending'}
					{@const borderColor = isSelected
						? '#f7d98e'
						: isDiscovered
							? '#c99b44'
							: isAvailable
								? '#d9af59'
								: isPending
									? '#6c5a44'
									: '#5a534c'}
					{@const fillColor = isSelected
						? '#2f2216'
						: isDiscovered
							? '#271e13'
							: isAvailable
								? '#211910'
								: isPending
									? '#1a1612'
									: '#161413'}
					{@const opacity = isSelected || isConnected ? 1 : !matchesFilter ? 0.34 : 0.88}

					<g
						data-node-id={node.id}
						transform={`translate(${nodeLayout.x}, ${nodeLayout.y})`}
						role="button"
						tabindex="0"
						aria-label={`${node.name}${node.isPassive ? ' (Passive)' : ''} — ${formatStratumLabel(evalNode.stratum)} ${isPending ? 'Pending Design' : formatProficiency(nodeLayout.requiredProficiency)} (${evalNode.state})`}
						aria-pressed={isSelected}
						{opacity}
						filter={isSelected
							? 'url(#ka-glow-selected)'
							: isAvailable
								? 'url(#ka-glow-available)'
								: undefined}
						class="cursor-pointer transition-opacity focus:outline-none"
						onclick={(e) => {
							e.stopPropagation();
							onSelectNode(node.id);
						}}
						onkeydown={(e) => handleKeyActivate(e, () => onSelectNode(node.id))}
						onpointerenter={() => onHoverNode(node.id)}
						onpointerleave={() => onHoverNode(null)}
					>
						<title>
							{node.name}{node.isPassive ? ' (P)' : ''} — {formatStratumLabel(
								evalNode.stratum
							)}{isPending
								? ' · Pending Design'
								: ` · Requires${node.disciplineRequirements
										.map(
											(req) =>
												` ${disciplinesById[req.disciplineId]?.name ?? req.disciplineId} ${formatProficiency(req.minProficiency)}`
										)
										.join(',')}`}
						</title>
						{#if evalNode.isHybrid}
							<polygon
								points={`-${HALF_W - 12},-${HALF_H} ${HALF_W - 12},-${HALF_H} ${HALF_W},-${HALF_H - 12} ${HALF_W},${HALF_H - 12} ${HALF_W - 12},${HALF_H} -${HALF_W - 12},${HALF_H} -${HALF_W},${HALF_H - 12} -${HALF_W},-${HALF_H - 12}`}
								fill={fillColor}
								stroke={borderColor}
								stroke-width={isSelected ? 2.6 : 1.9}
								stroke-dasharray={isLocked || isPending ? '6 4' : undefined}
							/>
							<polygon
								points={`-${HALF_W - 16},-${HALF_H - 4} ${HALF_W - 16},-${HALF_H - 4} ${HALF_W - 4},-${HALF_H - 16} ${HALF_W - 4},${HALF_H - 16} ${HALF_W - 16},${HALF_H - 4} -${HALF_W - 16},${HALF_H - 4} -${HALF_W - 4},${HALF_H - 16} -${HALF_W - 4},-${HALF_H - 16}`}
								fill="none"
								stroke={isAvailable ? '#b78936' : isDiscovered ? '#8a6b31' : '#3d3731'}
								stroke-width="1"
							/>
						{:else}
							<rect
								x={-HALF_W}
								y={-HALF_H}
								width={RADIAL_NODE_WIDTH}
								height={RADIAL_NODE_HEIGHT}
								rx="6"
								fill={fillColor}
								stroke={borderColor}
								stroke-width={isSelected ? 2.6 : 1.8}
								stroke-dasharray={isLocked || isPending ? '6 4' : undefined}
							/>
							<rect
								x={-HALF_W + 4}
								y={-HALF_H + 4}
								width={RADIAL_NODE_WIDTH - 8}
								height={RADIAL_NODE_HEIGHT - 8}
								rx="3"
								fill="none"
								stroke={isAvailable ? '#b78936' : isDiscovered ? '#8a6b31' : '#38322c'}
								stroke-width="1"
							/>
						{/if}

						{#if isDiscovered}
							<circle cx={-HALF_W + 8} cy={-HALF_H + 8} r="1.8" fill="#e5be6d" />
							<circle cx={HALF_W - 8} cy={-HALF_H + 8} r="1.8" fill="#e5be6d" />
							<circle cx={-HALF_W + 8} cy={HALF_H - 8} r="1.8" fill="#e5be6d" />
							<circle cx={HALF_W - 8} cy={HALF_H - 8} r="1.8" fill="#e5be6d" />
						{/if}

						<!-- Discipline Sigil(s) top-left -->
						<g transform={`translate(${-HALF_W + 12}, ${-HALF_H + 9})`}>
							{#each node.disciplineIds.slice(0, 3) as dId, idx (dId)}
								{@const disc = disciplinesById[dId]}
								{#if disc}
									<g transform={`translate(${idx * 16}, 0)`}>
										<rect
											width="14"
											height="14"
											rx="2.5"
											fill="#0f0c09"
											stroke={disc.accentColor}
											stroke-width="1"
										/>
										<svg x="1.5" y="1.5" width="11" height="11" style="color: {disc.accentColor};">
											<DisciplineSigilSvg sigil={disc.sigil} class="h-[11px] w-[11px]" />
										</svg>
									</g>
								{/if}
							{/each}
						</g>

						<!-- Discovery State Seal top-right -->
						<g transform={`translate(${HALF_W - 24}, ${-HALF_H + 8})`}>
							<circle
								cx="8"
								cy="8"
								r="7.5"
								fill={isDiscovered ? '#5f4318' : isAvailable ? '#3f2e12' : '#1f1c1a'}
								stroke={isDiscovered ? '#f2cc77' : isAvailable ? '#e4b75c' : '#6c635b'}
								stroke-width="1.2"
							/>
							<svg
								x="2.5"
								y="2.5"
								width="11"
								height="11"
								style="color: {isDiscovered ? '#f7dfa0' : isAvailable ? '#f3cc73' : '#9c9288'};"
							>
								<DisciplineSigilSvg stateBadge={evalNode.state} class="h-[11px] w-[11px]" />
							</svg>
						</g>

						<!-- Title -->
						{#if lines.length === 1}
							<text
								x="0"
								y="8"
								text-anchor="middle"
								fill={isLocked ? '#b7ada0' : '#f4e9d3'}
								font-family="Cinzel, Georgia, serif"
								font-size="10.5"
								font-weight="700"
								letter-spacing="0.02em"
							>
								{lines[0]}
							</text>
						{:else}
							<text
								x="0"
								y="2"
								text-anchor="middle"
								fill={isLocked ? '#b7ada0' : '#f4e9d3'}
								font-family="Cinzel, Georgia, serif"
								font-size="10"
								font-weight="700"
								letter-spacing="0.02em"
							>
								{lines[0]}
							</text>
							<text
								x="0"
								y="14.5"
								text-anchor="middle"
								fill={isLocked ? '#b7ada0' : '#f4e9d3'}
								font-family="Cinzel, Georgia, serif"
								font-size="10"
								font-weight="700"
								letter-spacing="0.02em"
							>
								{lines[1]}
							</text>
						{/if}

						<!-- Bottom metadata: discipline/seam + exact integer requirement -->
						<g transform={`translate(0, ${HALF_H - 7.5})`}>
							<text
								x={-HALF_W + 12}
								y="0"
								fill={primaryDiscipline?.accentColor ?? '#a69882'}
								font-family="Inter, sans-serif"
								font-size="7.4"
								font-weight="600"
								letter-spacing="0.04em"
							>
								{nodeLayout.seamId
									? 'SEAM'
									: evalNode.isHybrid
										? 'HYBRID'
										: (primaryDiscipline?.name.toUpperCase() ?? '')}{node.isPassive ? ' · P' : ''}
							</text>
							<text
								x={HALF_W - 12}
								y="0"
								text-anchor="end"
								fill={isLocked || isPending ? '#a79c8f' : '#f1d084'}
								font-family="Inter, sans-serif"
								font-size="8.2"
								font-weight="700"
							>
								{isPending ? 'PENDING' : formatProficiency(nodeLayout.requiredProficiency)}
							</text>
						</g>
					</g>
				{/if}
			{/each}

			<!-- 4. Nine Canonical Discipline Sector Plaques (high visual hierarchy) -->
			{#each layout.sectors as sector (sector.disciplineId)}
				{@const disc = disciplinesById[sector.disciplineId]}
				{#if disc}
					{@const value = proficiencies[disc.id] ?? 0}
					{@const stratum = getStratumForProficiency(value)}
					{@const isActive = disciplineFilterId === disc.id}
					{@const dimmed = Boolean(disciplineFilterId) && !isActive}
					<g
						data-sector-id={disc.id}
						transform={`translate(${sector.labelX}, ${sector.labelY})`}
						role="button"
						tabindex="0"
						aria-label={`${disc.name} sector — ${formatProficiency(value)} ${formatStratumLabel(stratum)}`}
						aria-pressed={isActive}
						opacity={dimmed ? 0.58 : 1}
						filter={isActive ? 'url(#ka-glow-selected)' : undefined}
						class="cursor-pointer transition-opacity focus:outline-none"
						onclick={(e) => {
							e.stopPropagation();
							onSelectSector(disc.id, viewportWidth, viewportHeight);
						}}
						onkeydown={(e) =>
							handleKeyActivate(e, () => onSelectSector(disc.id, viewportWidth, viewportHeight))}
					>
						<rect
							x={-SECTOR_PLAQUE_W / 2}
							y={-SECTOR_PLAQUE_H / 2}
							width={SECTOR_PLAQUE_W}
							height={SECTOR_PLAQUE_H}
							rx="5"
							fill={isActive ? '#322314' : '#1d1712'}
							stroke={isActive ? '#f5d282' : disc.accentColor}
							stroke-width={isActive ? 2.4 : 1.7}
						/>
						<rect
							x={-SECTOR_PLAQUE_W / 2 + 3}
							y={-SECTOR_PLAQUE_H / 2 + 3}
							width={SECTOR_PLAQUE_W - 6}
							height={SECTOR_PLAQUE_H - 6}
							rx="3"
							fill="none"
							stroke={isActive ? '#c99c4a' : '#4a3d2d'}
							stroke-width="0.9"
						/>
						<svg
							x={-SECTOR_PLAQUE_W / 2 + 9}
							y="-10"
							width="20"
							height="20"
							style="color: {disc.accentColor};"
						>
							<DisciplineSigilSvg sigil={disc.sigil} class="h-5 w-5" />
						</svg>
						<text
							x={-SECTOR_PLAQUE_W / 2 + 34}
							y="-3"
							fill={isActive ? '#fae19e' : '#f2e4c7'}
							font-family="Cinzel, Georgia, serif"
							font-size="11.2"
							font-weight="700"
							letter-spacing="0.03em"
						>
							{disc.name}
						</text>
						<text
							x={-SECTOR_PLAQUE_W / 2 + 34}
							y="12"
							fill="#d4bc88"
							font-family="Inter, sans-serif"
							font-size="9.5"
							font-weight="600"
						>
							{formatProficiency(value)} · {formatStratumLabel(stratum)}
						</text>
					</g>
				{/if}
			{/each}

			<!-- 5. Central Hub Astrolabe Medallion (highest visual hierarchy) -->
			<g
				data-atlas-hub="true"
				role="button"
				tabindex="0"
				aria-label="Fit entire Knowledge Atlas wheel and clear discipline filter"
				class="cursor-pointer focus:outline-none"
				onclick={(e) => {
					e.stopPropagation();
					onResetHub(viewportWidth, viewportHeight);
				}}
				onkeydown={(e) => handleKeyActivate(e, () => onResetHub(viewportWidth, viewportHeight))}
			>
				<circle cx="0" cy="0" r={HUB_RADIUS + 8} fill="#0e0a07" stroke="#8f6c35" stroke-width="2" />
				<circle
					cx="0"
					cy="0"
					r={HUB_RADIUS}
					fill="url(#ka-hub-grad)"
					stroke="#d4aa58"
					stroke-width="3"
				/>
				<circle
					cx="0"
					cy="0"
					r={HUB_RADIUS - 11}
					fill="none"
					stroke="#785b2e"
					stroke-width="1.2"
					stroke-dasharray="4 4"
				/>
				<polygon points="0,-108 6,-99 0,-90 -6,-99" fill="#d9b162" />
				<polygon points="0,108 6,99 0,90 -6,99" fill="#d9b162" />
				<polygon points="-108,0 -99,6 -90,0 -99,-6" fill="#d9b162" />
				<polygon points="108,0 99,6 90,0 99,-6" fill="#d9b162" />

				<text
					x="0"
					y="-26"
					text-anchor="middle"
					fill="#b8985f"
					font-family="Cinzel, Georgia, serif"
					font-size="11"
					font-weight="600"
					letter-spacing="0.16em"
				>
					FREELANDS
				</text>
				<text
					x="0"
					y="-1"
					text-anchor="middle"
					fill="#f6da92"
					font-family="Cinzel, Georgia, serif"
					font-size="16.5"
					font-weight="700"
					letter-spacing="0.08em"
				>
					KNOWLEDGE
				</text>
				<text
					x="0"
					y="20"
					text-anchor="middle"
					fill="#ebd08f"
					font-family="Cinzel, Georgia, serif"
					font-size="14"
					font-weight="700"
					letter-spacing="0.14em"
				>
					ATLAS
				</text>
				<rect
					x="-60"
					y="32"
					width="120"
					height="22"
					rx="3"
					fill="#17110b"
					stroke="#9e783d"
					stroke-width="1"
				/>
				<text
					x="0"
					y="46.5"
					text-anchor="middle"
					fill="#f2d692"
					font-family="Inter, sans-serif"
					font-size="9.5"
					font-weight="600"
					letter-spacing="0.05em"
				>
					{formatStratumLabel(highestStratum).toUpperCase()} · {globalCapacity} CAP
				</text>
			</g>
		</g>
	</svg>

	<!-- Top-right floating viewport controls -->
	<div
		class="fl-iron absolute top-3 right-3 flex items-center gap-1 rounded-xs px-1.5 py-1 text-[11px]"
	>
		<button
			type="button"
			onclick={() => onZoomOut(viewportWidth, viewportHeight)}
			title="Zoom out"
			aria-label="Zoom out"
			class="h-6 w-6 rounded-xs border border-[#564d42] bg-[#1a1612] text-[#ece4d3] hover:border-[#b5873e]"
		>
			−
		</button>
		<span class="min-w-[42px] text-center font-mono text-[10px] text-[#e5c988]">
			{Math.round(zoom * 100)}%
		</span>
		<button
			type="button"
			onclick={() => onZoomIn(viewportWidth, viewportHeight)}
			title="Zoom in"
			aria-label="Zoom in"
			class="h-6 w-6 rounded-xs border border-[#564d42] bg-[#1a1612] text-[#ece4d3] hover:border-[#b5873e]"
		>
			+
		</button>
		<button
			type="button"
			onclick={() => onFit(viewportWidth, viewportHeight)}
			title="Fit full 9-discipline wheel to viewport"
			class="ml-1 rounded-xs border border-[#7c6137] bg-[#241b11] px-2 py-0.5 font-display text-[10px] font-semibold tracking-wider text-[#f3d48c] uppercase hover:border-[#d4ab62]"
		>
			Fit Wheel
		</button>
	</div>

	<!-- Bottom-left legend -->
	<div
		class="fl-iron pointer-events-none absolute bottom-3 left-3 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-xs px-2.5 py-1.5 text-[10px] text-[#d6cbb4]"
	>
		{#if nodes.length > 0}
			<span class="inline-flex items-center gap-1">
				<span class="text-[#9c9288]">
					<DisciplineSigilSvg stateBadge="locked" class="h-3.5 w-3.5" />
				</span>
				Locked (dashed)
			</span>
			<span class="inline-flex items-center gap-1">
				<span class="text-[#f3cc73]">
					<DisciplineSigilSvg stateBadge="available" class="h-3.5 w-3.5" />
				</span>
				Available (double rim)
			</span>
			<span class="inline-flex items-center gap-1">
				<span class="text-[#f7dfa0]">
					<DisciplineSigilSvg stateBadge="discovered" class="h-3.5 w-3.5" />
				</span>
				Discovered (riveted)
			</span>
		{/if}
		<span class="inline-flex items-center gap-1">
			<span class="inline-block h-2.5 w-2.5 rotate-45 border border-[#c99b44] bg-[#271e13]"></span>
			Adjacent Seam
		</span>
		{#if nodes.length > 0}
			<span class="inline-flex items-center gap-1">
				<span class="inline-block w-4 border-t-2 border-dotted border-[#c49257]"></span>
				Cross-sector arc
			</span>
		{/if}
	</div>
</div>
