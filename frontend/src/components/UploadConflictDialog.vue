<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'

export type UploadConflictChoice = 'replace' | 'keep_both'
export type UploadConflictAction = UploadConflictChoice | 'cancel'
export type UploadConflictDecision = { action: UploadConflictAction; applyToAll: boolean }

const props = defineProps<{
  open: boolean
  fileName: string
  defaultChoice?: UploadConflictChoice
}>()

const emit = defineEmits<{
  (e: 'choose', decision: UploadConflictDecision): void
}>()

const choice = ref<UploadConflictChoice>(props.defaultChoice ?? 'replace')
const applyToAll = ref(false)

watch(
  () => props.open,
  async (isOpen) => {
    if (!isOpen) return
    choice.value = props.defaultChoice ?? 'replace'
    applyToAll.value = false
    await nextTick()
  }
)

function emitDecision(action: UploadConflictAction) {
  emit('choose', { action, applyToAll: !!applyToAll.value })
}

function onKeydown(e: KeyboardEvent) {
  if (!props.open) return
  if (e.key === 'Escape') {
    e.preventDefault()
    emitDecision('cancel')
  }
  if (e.key === 'Enter') {
    e.preventDefault()
    emitDecision(choice.value)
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
    <div v-if="open" class="udRoot" @contextmenu.prevent>
      <div class="udBackdrop" @pointerdown="emitDecision('cancel')"></div>
      <div class="udPanel" role="dialog" aria-modal="true" @pointerdown.stop>
        <div class="udTitle">Upload options</div>
        <div class="udMsg">
          <strong>{{ fileName }}</strong> already exists in this location.
          Do you want to replace the existing file with a new version or keep both files?
        </div>

        <label class="udOpt">
          <input type="radio" name="uploadConflict" value="replace" v-model="choice" />
          <span class="udOptText">Replace existing file</span>
        </label>

        <label class="udOpt">
          <input type="radio" name="uploadConflict" value="keep_both" v-model="choice" />
          <span class="udOptText">Keep both files (auto rename)</span>
        </label>

        <label class="udApply">
          <input type="checkbox" v-model="applyToAll" />
          <span class="udApplyText">Apply to all conflicts</span>
        </label>

        <div class="udActions">
          <button class="udBtn" type="button" @click="emitDecision('cancel')">Cancel</button>
          <button class="udBtn primary" type="button" @click="emitDecision(choice)">Upload</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.udRoot {
  position: fixed;
  inset: 0;
  z-index: 10000;
}

.udBackdrop {
  position: absolute;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
}

.udPanel {
  position: fixed;
  left: 50%;
  top: 18%;
  transform: translateX(-50%);
  width: min(620px, calc(100vw - 32px));
  background: var(--panel);
  color: var(--text);
  border: 1px solid var(--border);
  border-radius: 14px;
  box-shadow: 0 18px 60px rgba(0, 0, 0, 0.6);
  padding: 18px;
}

.udTitle {
  font-size: 20px;
  font-weight: 800;
  margin-bottom: 12px;
}

.udMsg {
  font-size: 13px;
  color: var(--muted);
  margin-bottom: 14px;
  line-height: 1.45;
}

.udOpt {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 12px;
  border: 1px solid var(--border);
  background: rgba(255, 255, 255, 0.02);
  margin-bottom: 10px;
  cursor: pointer;
}

.udOpt:hover {
  background: rgba(255, 255, 255, 0.06);
}

.udOptText {
  font-size: 14px;
  color: var(--text);
}

.udApply {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 6px;
  user-select: none;
  cursor: pointer;
}

.udApplyText {
  font-size: 13px;
  color: var(--muted);
}

.udActions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 14px;
}

.udBtn {
  border: 1px solid var(--border);
  background: rgba(255, 255, 255, 0.03);
  color: var(--text);
  border-radius: 12px;
  padding: 10px 16px;
  cursor: pointer;
}

.udBtn:hover {
  background: rgba(255, 255, 255, 0.06);
}

.udBtn.primary {
  border-color: rgba(96, 165, 250, 0.45);
  background: rgba(37, 99, 235, 0.75);
}
</style>
