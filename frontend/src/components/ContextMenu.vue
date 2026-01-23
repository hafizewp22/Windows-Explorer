<script setup lang="ts">
export type ContextMenuItem =
    | {
        type?: 'item'
        label: string
        disabled?: boolean
        danger?: boolean
        shortcut?: string
        onClick: () => void | Promise<void>
    }
    | { type: 'separator' }

const props = defineProps<{
    open: boolean
    x: number
    y: number
    items: ContextMenuItem[]
}>()

const emit = defineEmits<{
    (e: 'close'): void
}>()

async function onItemClick(item: ContextMenuItem) {
    if (item.type === 'separator') return
    if (item.disabled) return
    try {
        await item.onClick()
    } finally {
        emit('close')
    }
}
</script>

<template>
    <Teleport to="body">
        <div v-if="open" class="cmRoot" @contextmenu.prevent>
            <div class="cmBackdrop" @pointerdown="emit('close')" />
            <div class="cmMenu" :style="{ left: x + 'px', top: y + 'px' }" @pointerdown.stop>
                <template v-for="(it, idx) in items" :key="idx">
                    <div v-if="it.type === 'separator'" class="cmSep" />
                    <button v-else class="cmItem" :class="{ danger: it.danger }" :disabled="it.disabled" type="button"
                        @click="onItemClick(it)">
                        <span class="cmLabel">{{ it.label }}</span>
                        <span v-if="it.shortcut" class="cmShortcut">{{ it.shortcut }}</span>
                    </button>
                </template>
            </div>
        </div>
    </Teleport>
</template>

<style scoped>
.cmRoot {
    position: fixed;
    inset: 0;
    z-index: 9999;
}

.cmBackdrop {
    position: absolute;
    inset: 0;
    background: transparent;
}

.cmMenu {
    position: fixed;
    min-width: 220px;
    padding: 6px;
    background: var(--panel);
    color: var(--text);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: 0 16px 44px rgba(0, 0, 0, 0.45);
}

.cmItem {
    width: 100%;
    border: 0;
    background: transparent;
    padding: 8px 10px;
    border-radius: 8px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    text-align: left;
    cursor: pointer;
}

.cmItem:hover:not(:disabled) {
    background: var(--hover);
}

.cmItem:disabled {
    opacity: 0.5;
    cursor: not-allowed;
}

.cmItem.danger {
    color: rgb(248 113 113);
}

.cmSep {
    height: 1px;
    background: var(--border2);
    margin: 6px 6px;
}

.cmLabel {
    font-size: 13px;
}

.cmShortcut {
    font-size: 12px;
    color: var(--muted);
}
</style>
