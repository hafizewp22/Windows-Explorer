<script setup lang="ts">
import { nextTick } from 'vue'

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
    | {
        type: 'color-palette'
        label?: string
        colors: string[]
        value?: string | null
        allowClear?: boolean
        onPick: (color: string | null) => void | Promise<void>
    }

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
    if (item.type === 'color-palette') return
    if (item.disabled) return

    // Close first so the menu disappears even if the action opens an async dialog.
    emit('close')
    await nextTick()
    await item.onClick()
}

async function onPickColor(item: Extract<ContextMenuItem, { type: 'color-palette' }>, color: string | null) {
    // Close first so the menu disappears even if the action triggers async work.
    emit('close')
    await nextTick()
    await item.onPick(color)
}
</script>

<template>
    <Teleport to="body">
        <div v-if="open" class="cmRoot" @contextmenu.prevent>
            <div class="cmBackdrop" @pointerdown="emit('close')" />
            <div class="cmMenu" :style="{ left: x + 'px', top: y + 'px' }" @pointerdown.stop>
                <template v-for="(it, idx) in items" :key="idx">
                    <div v-if="it.type === 'separator'" class="cmSep" />
                    <div v-else-if="it.type === 'color-palette'" class="cmPalette">
                        <div v-if="it.label" class="cmPaletteLabel">{{ it.label }}</div>
                        <div class="cmPaletteGrid">
                            <button v-if="it.allowClear" type="button" class="cmSwatch cmSwatchClear"
                                :class="{ selected: !it.value }" title="No color"
                                @click="onPickColor(it, null)">
                                <span class="cmSwatchX">×</span>
                            </button>
                            <button v-for="c in it.colors" :key="c" type="button" class="cmSwatch"
                                :style="{ background: c }" :class="{ selected: (it.value ?? null) === c }"
                                @click="onPickColor(it, c)">
                                <span v-if="(it.value ?? null) === c" class="cmSwatchCheck">✓</span>
                            </button>
                        </div>
                    </div>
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

.cmPalette {
    padding: 8px 8px 10px 8px;
    border-radius: 10px;
}

.cmPaletteLabel {
    font-size: 12px;
    color: var(--muted);
    margin-bottom: 8px;
}

.cmPaletteGrid {
    display: grid;
    grid-template-columns: repeat(8, 22px);
    gap: 8px;
}

.cmSwatch {
    width: 22px;
    height: 22px;
    border-radius: 999px;
    border: 1px solid rgba(255, 255, 255, 0.14);
    background: transparent;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: white;
    padding: 0;
}

.cmSwatch:hover {
    filter: brightness(1.06);
}

.cmSwatch.selected {
    box-shadow: 0 0 0 2px rgba(96, 165, 250, 0.7);
    border-color: rgba(96, 165, 250, 0.55);
}

.cmSwatchCheck {
    font-size: 14px;
    line-height: 1;
    text-shadow: 0 1px 2px rgba(0, 0, 0, 0.6);
}

.cmSwatchClear {
    background: transparent;
    border: 1px dashed rgba(255, 255, 255, 0.22);
    color: var(--muted);
}

.cmSwatchX {
    font-size: 16px;
    line-height: 1;
}

.cmLabel {
    font-size: 13px;
}

.cmShortcut {
    font-size: 12px;
    color: var(--muted);
}
</style>
