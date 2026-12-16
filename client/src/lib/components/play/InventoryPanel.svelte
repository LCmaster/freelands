<script lang="ts">
	import EquipmentColumn from '#lib/components/play/EquipmentColumn.svelte';
	import InventoryGrid from '#lib/components/play/InventoryGrid.svelte';
	import ItemInspectPanel, {
		type SelectedItemDetail
	} from '#lib/components/play/ItemInspectPanel.svelte';
	import QuantityModal from '#lib/components/play/QuantityModal.svelte';
	import { EQUIPMENT_SLOT_ORDER, sellUnitPrice } from '#lib/game/shop.ts';
	import type { CharacterAttributes } from '#lib/net/characters.ts';
	import type {
		HealthSnapshot,
		InventorySlotSnapshot,
		ItemSummarySnapshot,
		ResourceSnapshot
	} from '#lib/protocol/index.ts';

	interface Props {
		open: boolean;
		characterName?: string;
		health?: HealthSnapshot;
		stamina?: ResourceSnapshot;
		attributes?: CharacterAttributes;
		gold: number;
		capacity: number;
		slots: InventorySlotSnapshot[];
		equipment: Record<string, ItemSummarySnapshot>;
		merchantOpen?: boolean;
		cooldownSeconds?: number;
		disabled?: boolean;
		onUse?: (slot: number) => void;
		onEquip: (slot: number) => void;
		onUnequip: (slot: string) => void;
		onSell?: (slot: number, quantity: number) => void;
		onDrop?: (slot: number, quantity: number) => void;
		onClose: () => void;
	}

	type SelectionTarget =
		{ source: 'inventory'; slot: number } | { source: 'equipment'; slotKey: string };

	type PendingQuantityAction = { mode: 'drop' | 'sell'; slot: number };

	let {
		open,
		characterName = '',
		health,
		stamina,
		attributes,
		gold,
		capacity,
		slots,
		equipment,
		merchantOpen = false,
		cooldownSeconds = 0,
		disabled = false,
		onUse,
		onEquip,
		onUnequip,
		onSell,
		onDrop,
		onClose
	}: Props = $props();

	let selectedTarget = $state<SelectionTarget | null>(null);
	let pendingAction = $state<PendingQuantityAction | null>(null);

	let activeQuantityAction = $derived.by(() => {
		const action = pendingAction;
		if (!action) return null;
		const entry = slots.find((itemSlot) => itemSlot.slot === action.slot);
		if (!entry || entry.item.quantity < 2) return null;
		if (action.mode === 'sell' && (!merchantOpen || !onSell || entry.item.type === 'currency')) {
			return null;
		}
		return { mode: action.mode, entry };
	});

	$effect(() => {
		if (!open || (pendingAction?.mode === 'sell' && !merchantOpen)) {
			pendingAction = null;
		}
	});

	let activeInspect = $derived.by<SelectedItemDetail | null>(() => {
		const target = selectedTarget;
		if (target?.source === 'inventory') {
			const match = slots.find((entry) => entry.slot === target.slot);
			if (match) {
				return { source: 'inventory', slot: match.slot, item: match.item };
			}
		} else if (target?.source === 'equipment') {
			const eqItem = equipment[target.slotKey];
			if (eqItem) {
				return { source: 'equipment', slotKey: target.slotKey, item: eqItem };
			}
		}

		const firstSlot = slots[0];
		if (firstSlot) {
			return { source: 'inventory', slot: firstSlot.slot, item: firstSlot.item };
		}

		for (const slotKey of EQUIPMENT_SLOT_ORDER) {
			const eqItem = equipment[slotKey];
			if (eqItem) {
				return { source: 'equipment', slotKey, item: eqItem };
			}
		}

		return null;
	});

	function handleInventoryDoubleClick(entry: InventorySlotSnapshot) {
		if (disabled) return;
		if (entry.item.type === 'equipment') {
			onEquip(entry.slot);
		} else if (entry.item.type === 'consumable' && onUse && cooldownSeconds <= 0) {
			onUse(entry.slot);
		}
	}

	function requestDrop(entry: InventorySlotSnapshot) {
		if (disabled || !onDrop) return;
		if (entry.item.quantity <= 1) {
			onDrop(entry.slot, 1);
			return;
		}
		selectedTarget = { source: 'inventory', slot: entry.slot };
		pendingAction = { mode: 'drop', slot: entry.slot };
	}

	function requestSell(entry: InventorySlotSnapshot) {
		if (disabled || !merchantOpen || !onSell || entry.item.type === 'currency') return;
		if (entry.item.quantity <= 1) {
			onSell(entry.slot, 1);
			return;
		}
		selectedTarget = { source: 'inventory', slot: entry.slot };
		pendingAction = { mode: 'sell', slot: entry.slot };
	}

	function confirmQuantityAction(quantity: number) {
		if (disabled || !activeQuantityAction) return;
		const { mode, entry } = activeQuantityAction;
		if (mode === 'sell') {
			onSell?.(entry.slot, quantity);
		} else {
			onDrop?.(entry.slot, quantity);
		}
		pendingAction = null;
	}

	function cancelQuantityAction() {
		pendingAction = null;
	}

	function handleClose() {
		pendingAction = null;
		onClose();
	}

	function handleInventoryContextMenu(event: MouseEvent, entry: InventorySlotSnapshot) {
		event.preventDefault();
		event.stopPropagation();
		requestDrop(entry);
	}
</script>

{#if open}
	<div
		class="pointer-events-none fixed inset-0 z-30 flex items-center p-3 sm:p-5 {merchantOpen
			? 'justify-center lg:justify-end lg:pr-5'
			: 'justify-center'}"
	>
		<aside
			aria-label="Character inventory"
			class="pointer-events-auto relative flex max-h-[calc(100vh-5.5rem)] w-full flex-col items-center {merchantOpen
				? 'max-w-[920px]'
				: 'max-w-[1060px]'}"
		>
			<!-- 3-Column Frame -->
			<div
				class="grid w-full grid-cols-1 items-start overflow-y-auto pt-1 lg:grid-cols-[270px_minmax(0,1fr)_272px] lg:overflow-visible"
			>
				<!-- Left + Middle Main Iron-Brass Window -->
				<div
					class="fl-frame-iron-brass fl-wood grid grid-cols-1 lg:col-span-2 lg:grid-cols-[260px_minmax(0,1fr)]"
				>
					<EquipmentColumn
						{characterName}
						{health}
						{stamina}
						{attributes}
						{equipment}
						selectedSlotKey={activeInspect?.source === 'equipment' ? activeInspect.slotKey : null}
						{disabled}
						onSelectSlot={(slotKey) => (selectedTarget = { source: 'equipment', slotKey })}
						{onUnequip}
					/>

					<InventoryGrid
						{gold}
						{capacity}
						{slots}
						selectedSlot={activeInspect?.source === 'inventory' ? activeInspect.slot : null}
						onSelectSlot={(slot) => (selectedTarget = { source: 'inventory', slot })}
						onDoubleClickSlot={handleInventoryDoubleClick}
						onContextMenuSlot={handleInventoryContextMenu}
						onClose={handleClose}
					/>
				</div>

				<ItemInspectPanel
					{activeInspect}
					{merchantOpen}
					{cooldownSeconds}
					{disabled}
					{onUse}
					{onEquip}
					{onUnequip}
					onSell={onSell ? requestSell : undefined}
					onDrop={onDrop ? requestDrop : undefined}
				/>
			</div>
		</aside>
	</div>

	<QuantityModal
		open={Boolean(activeQuantityAction)}
		title={activeQuantityAction?.mode === 'sell' ? 'SELL ITEMS' : 'DROP ITEMS'}
		prompt={activeQuantityAction?.mode === 'sell'
			? 'How many would you like to sell?'
			: 'How many would you like to drop?'}
		item={activeQuantityAction?.entry.item ?? null}
		maxQuantity={activeQuantityAction?.entry.item.quantity ?? 1}
		subtitle={activeQuantityAction ? `In pack: ×${activeQuantityAction.entry.item.quantity}` : ''}
		unitGoldPrice={activeQuantityAction?.mode === 'sell'
			? sellUnitPrice(activeQuantityAction.entry.item)
			: undefined}
		goldSummaryLabel="Payout"
		confirmVerb={activeQuantityAction?.mode === 'sell' ? 'Sell' : 'Drop'}
		confirmVariant={activeQuantityAction?.mode === 'sell' ? 'brass' : 'crimson'}
		{disabled}
		onConfirm={confirmQuantityAction}
		onCancel={cancelQuantityAction}
	/>
{/if}
