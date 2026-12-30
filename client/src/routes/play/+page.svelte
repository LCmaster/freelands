<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { authSession } from '#lib/auth/session.svelte.ts';
	import ConnectionOverlay from '#lib/components/play/ConnectionOverlay.svelte';
	import DeathOverlay from '#lib/components/play/DeathOverlay.svelte';
	import DialoguePanel from '#lib/components/play/DialoguePanel.svelte';
	import InventoryPanel from '#lib/components/play/InventoryPanel.svelte';
	import KnowledgeAtlasModal from '#lib/components/knowledge/KnowledgeAtlasModal.svelte';
	import LootPanel from '#lib/components/play/LootPanel.svelte';
	import PerfOverlay from '#lib/components/play/PerfOverlay.svelte';
	import PlayHud from '#lib/components/play/PlayHud.svelte';
	import QuestLogPanel from '#lib/components/play/QuestLogPanel.svelte';
	import ShopPanel from '#lib/components/play/ShopPanel.svelte';
	import StageChat from '#lib/components/play/StageChat.svelte';
	import TechniqueBar from '#lib/components/play/TechniqueBar.svelte';
	import ProtectedRouteGuard from '#lib/components/ui/ProtectedRouteGuard.svelte';
	import type { PerfStatsSnapshot } from '#lib/game/engine/perf-stats.ts';
	import {
		DEFAULT_GRAPHICS_QUALITY,
		GRAPHICS_QUALITY_ORDER,
		loadGraphicsQuality,
		saveGraphicsQuality,
		type GraphicsQuality
	} from '#lib/game/graphics-settings.ts';
	import StageCanvas from '#lib/game/StageCanvas.svelte';
	import { STAGE_SIZE, WorldController } from '#lib/game/world-state.svelte.ts';
	import type { TechniqueDefSnapshot } from '#lib/protocol/index.ts';

	const world = new WorldController();
	let graphicsQuality = $state<GraphicsQuality>(DEFAULT_GRAPHICS_QUALITY);
	let perfOpen = $state(false);
	let perfStats = $state<PerfStatsSnapshot | null>(null);

	function setQuality(next: GraphicsQuality) {
		graphicsQuality = next;
		saveGraphicsQuality(next);
	}

	function cycleQuality() {
		const idx = GRAPHICS_QUALITY_ORDER.indexOf(graphicsQuality);
		setQuality(GRAPHICS_QUALITY_ORDER[(idx + 1) % GRAPHICS_QUALITY_ORDER.length]);
	}

	function handleWindowKeyDown(event: KeyboardEvent) {
		if (event.key === 'F3') {
			event.preventDefault();
			perfOpen = !perfOpen;
			return;
		}
		world.handleKeyDown(event);
	}

	let techniquesById = $derived.by(() => {
		const map: Record<string, TechniqueDefSnapshot> = {};
		for (const t of world.progressionCatalog?.techniques ?? []) {
			map[t.id] = t;
		}
		return map;
	});

	onMount(() => {
		graphicsQuality = loadGraphicsQuality();
		world.init();
	});

	onDestroy(() => {
		world.destroy();
	});
</script>

<svelte:window onkeydown={handleWindowKeyDown} />

<svelte:head>
	<title>{world.stageName ? `${world.stageName} · Freelands` : 'Play · Freelands'}</title>
</svelte:head>

<ProtectedRouteGuard>
	{#if authSession.session}
		<div class="fixed inset-0 h-screen w-screen overflow-hidden bg-[#0e1013]">
			<StageCanvas
				entities={world.entities}
				localEntityId={world.localEntityId}
				attackTargetId={world.attackTargetId}
				recentHits={world.recentHits}
				recentAttacks={world.recentAttacks}
				apiBaseUrl={world.apiBaseUrl}
				stageSize={STAGE_SIZE}
				stageId={world.stageId}
				stageConfig={world.stageConfig}
				interactive={world.status === 'in_stage' && !world.isDead && !world.knowledgeOpen}
				{graphicsQuality}
				onMove={world.move}
				onInteract={world.interact}
				onPerfStats={(s) => {
					if (perfOpen) perfStats = s;
				}}
			/>

			<PlayHud
				status={world.status}
				stageName={world.stageName}
				tick={world.tick}
				entityCount={world.entities.length}
				username={authSession.session.username}
				loggingOut={world.loggingOut}
				inventoryCount={world.inventoryCount}
				inventoryOpen={world.inventoryOpen}
				onToggleInventory={world.toggleInventory}
				knowledgeOpen={world.knowledgeOpen}
				onToggleKnowledge={world.toggleKnowledge}
				questCount={world.activeQuestCount}
				questLogOpen={world.questLogOpen}
				onToggleQuestLog={world.toggleQuestLog}
				{graphicsQuality}
				onCycleQuality={cycleQuality}
				{perfOpen}
				onTogglePerf={() => (perfOpen = !perfOpen)}
				onReturnToLobby={world.returnToLobby}
				onLogout={() => void world.logout()}
			/>

			<PerfOverlay
				open={perfOpen}
				stats={perfStats}
				quality={graphicsQuality}
				onSelectQuality={setQuality}
				onClose={() => (perfOpen = false)}
			/>

			<ShopPanel
				open={world.shopOpen}
				merchantName={world.shopMerchantName}
				greeting={world.shopGreeting}
				gold={world.playerGold}
				offers={world.merchantOffers}
				disabled={world.isDead}
				onBuy={world.buyOffer}
				onClose={world.closeShop}
			/>

			<DialoguePanel
				open={world.dialogueOpen}
				npcName={world.dialogueNpcName}
				text={world.dialogueText}
				responses={world.dialogueResponses}
				isTerminal={world.dialogueIsTerminal}
				disabled={world.isDead}
				onChoose={world.chooseDialogueResponse}
				onClose={world.closeDialogue}
			/>

			<QuestLogPanel
				open={world.questLogOpen}
				quests={world.quests}
				disabled={world.isDead}
				onComplete={world.completeQuest}
				onAbandon={world.abandonQuest}
				onClose={world.closeQuestLog}
			/>

			<LootPanel
				open={world.lootOpen}
				containerName={world.lootName}
				items={world.lootItems}
				disabled={world.isDead}
				onTake={world.takeLoot}
				onClose={world.closeLoot}
			/>

			<InventoryPanel
				open={world.inventoryOpen}
				characterName={world.characterName}
				health={world.localHealth}
				stamina={world.localStamina}
				attributes={world.characterAttributes}
				gold={world.playerGold}
				capacity={world.inventoryCapacity}
				slots={world.inventorySlots}
				equipment={world.playerEquipment}
				merchantOpen={world.shopOpen && Boolean(world.merchantTargetId)}
				cooldownSeconds={world.consumableCooldownSeconds}
				disabled={world.isDead}
				onUse={world.useSlot}
				onEquip={world.equipSlot}
				onUnequip={world.unequipSlot}
				onSell={world.sellSlot}
				onDrop={world.dropSlot}
				onClose={world.closeInventory}
			/>

			<KnowledgeAtlasModal
				open={world.knowledgeOpen}
				activeTab={world.knowledgeTab}
				progression={world.progression}
				catalog={world.progressionCatalog}
				feedback={world.progressionFeedback}
				feedbackKind={world.progressionFeedbackKind}
				onSelectTab={world.setKnowledgeTab}
				onDiscoverTechnique={world.discoverTechnique}
				onUpdateLoadout={world.updateLoadout}
				onToggleTechnique={world.toggleTechnique}
				onClose={world.closeKnowledge}
			/>

			<TechniqueBar
				visible={world.status === 'in_stage' && !world.isDead && !world.knowledgeOpen}
				stamina={world.localStamina}
				focus={world.localFocus}
				loadout={world.progression?.loadout ?? []}
				equippedStatus={world.progression?.equipped_status ?? []}
				{techniquesById}
				queuedTechniqueId={world.queuedTechniqueId}
				cooldownDeadlines={world.techniqueCooldownDeadlines}
				nowMs={world.techniqueNowMs}
				toast={world.techniqueToast}
				onUseTechnique={world.useTechnique}
			/>

			<StageChat
				messages={world.messages}
				disabled={world.status !== 'in_stage' || world.isDead}
				onSend={world.sendChat}
			/>

			{#if world.status !== 'in_stage' && !(world.isDead && world.status === 'loading_stage')}
				<ConnectionOverlay
					mode={world.status}
					stageName={world.stageName}
					reason={world.disconnectReason}
					onReconnect={world.connect}
					onReturnToLobby={world.returnToLobby}
				/>
			{/if}

			<DeathOverlay
				visible={world.isDead}
				message={world.deathMessage}
				subtitle={world.deathSubtitle}
			/>
		</div>
	{/if}
</ProtectedRouteGuard>
