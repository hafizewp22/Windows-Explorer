<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'

export type DialogMode = 'confirm' | 'prompt'

const props = defineProps<{
    open: boolean
    title: string
    message?: string
    mode: DialogMode
    okText?: string
    cancelText?: string
    danger?: boolean
    initialValue?: string
    placeholder?: string
    suffix?: string
}>()

const emit = defineEmits<{
    (e: 'ok', value?: string): void
    (e: 'cancel'): void
}>()

const inputEl = ref<HTMLInputElement | null>(null)
const value = ref(props.initialValue ?? '')

watch(
    () => props.open,
    async (isOpen) => {
        if (!isOpen) return
        value.value = props.initialValue ?? ''
        await nextTick()
        if (props.mode === 'prompt') {
            inputEl.value?.focus()
            try {
                inputEl.value?.setSelectionRange(0, value.value.length)
            } catch {
                // ignore
            }
        }
    }
)

function onKeydown(e: KeyboardEvent) {
    if (!props.open) return
    if (e.key === 'Escape') {
        e.preventDefault()
        emit('cancel')
    }
    if (e.key === 'Enter') {
        e.preventDefault()
        emit('ok', props.mode === 'prompt' ? value.value : undefined)
    }
}

watch(
    () => props.open,
    (isOpen) => {
        if (isOpen) window.addEventListener('keydown', onKeydown)
        else window.removeEventListener('keydown', onKeydown)
    }
)

onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeydown)
})
</script>

<template>
    <Teleport to="body">
        <div v-if="open" class="dlgRoot" @contextmenu.prevent>
            <div class="dlgBackdrop" @pointerdown="emit('cancel')"></div>
            <div class="dlgPanel" role="dialog" aria-modal="true" @pointerdown.stop>
                <div class="dlgTitle">{{ title }}</div>
                <div v-if="message" class="dlgMsg">{{ message }}</div>

                <div v-if="mode === 'prompt'" class="dlgInputRow">
                    <input ref="inputEl" class="dlgInput" v-model="value" :placeholder="placeholder" />
                    <span v-if="suffix" class="dlgSuffix">{{ suffix }}</span>
                </div>

                <div class="dlgActions">
                    <button class="dlgBtn" type="button" @click="emit('cancel')">{{ cancelText ?? 'Cancel' }}</button>
                    <button class="dlgBtn" :class="{ danger }" type="button"
                        @click="emit('ok', mode === 'prompt' ? value : undefined)">
                        {{ okText ?? 'OK' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>

<style scoped>
.dlgRoot {
    position: fixed;
    inset: 0;
    z-index: 10000;
}

.dlgBackdrop {
    position: absolute;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
}

.dlgPanel {
    position: fixed;
    left: 50%;
    top: 22%;
    transform: translateX(-50%);
    width: min(520px, calc(100vw - 32px));
    background: var(--panel);
    color: var(--text);
    border: 1px solid var(--border);
    border-radius: 14px;
    box-shadow: 0 18px 60px rgba(0, 0, 0, 0.6);
    padding: 16px;
}

.dlgTitle {
    font-size: 16px;
    font-weight: 700;
    margin-bottom: 10px;
}

.dlgMsg {
    font-size: 13px;
    color: var(--muted);
    margin-bottom: 14px;
    white-space: pre-line;
}

.dlgInput {
    width: 100%;
    padding: 10px 12px;
    border-radius: 12px;
    border: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.02);
    color: var(--text);
    outline: none;
}

.dlgInputRow {
    display: flex;
    align-items: center;
    gap: 10px;
}

.dlgSuffix {
    padding: 9px 12px;
    border-radius: 12px;
    border: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.015);
    color: var(--muted);
    font-size: 13px;
    white-space: nowrap;
    user-select: none;
}

.dlgInput:focus {
    border-color: rgba(96, 165, 250, 0.65);
    box-shadow: 0 0 0 3px rgba(96, 165, 250, 0.18);
}

.dlgActions {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    margin-top: 14px;
}

.dlgBtn {
    border: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.03);
    color: var(--text);
    border-radius: 12px;
    padding: 9px 14px;
    cursor: pointer;
}

.dlgBtn:hover {
    background: rgba(255, 255, 255, 0.06);
}

.dlgBtn.danger {
    border-color: rgba(248, 113, 113, 0.35);
    color: rgb(248 113 113);
}
</style>
