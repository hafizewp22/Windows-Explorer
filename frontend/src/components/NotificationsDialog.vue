<script setup lang="ts">
import { computed } from 'vue'
import type { ActivityEntry } from '../api'

const props = defineProps<{ open: boolean; items: ActivityEntry[] }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'mark-read'): void; (e: 'open', entry: ActivityEntry): void }>()

const sorted = computed(() => props.items)

function fmtActor(e: ActivityEntry) {
  return e.actor?.displayName || e.actor?.email || 'Someone'
}

function fmtAction(e: ActivityEntry): string {
  const d: any = e.details ?? {}
  const name = typeof d?.name === 'string' ? d.name : ''

  switch (e.action) {
    case 'create':
      return `create${name ? ` "${name}"` : ''}`
    case 'upload':
      return `upload${name ? ` "${name}"` : ''}`
    case 'view':
      return 'view'
    case 'rename':
      return `rename${name ? ` → "${name}"` : ''}`
    case 'move':
      return 'move'
    case 'copy':
      return 'copy'
    case 'share':
      return `share${d?.permission ? ` (${d.permission})` : ''}`
    case 'unshare':
      return 'unshare'
    case 'comment':
      return 'comment'
    case 'trash':
      return `delete${name ? ` "${name}"` : ''}`
    case 'restore':
      return `restore${name ? ` "${name}"` : ''}`
    case 'delete_permanent':
      return `delete forever${name ? ` "${name}"` : ''}`
    default:
      return e.action
  }
}

function fmtTarget(e: ActivityEntry) {
  const d: any = e.details ?? {}
  const name = typeof d?.name === 'string' ? d.name : ''
  return `${e.resourceType} #${e.resourceId}${name ? ` (${name})` : ''}`
}

function fmtDetail(e: ActivityEntry): string {
  // Keep notifications compact; share already includes permission in fmtAction.
  if (e.action === 'share' || e.action === 'unshare') return ''
  if (!e.details) return ''
  try {
    if (typeof e.details === 'string') {
      const parsed = JSON.parse(e.details)
      if (parsed?.permission) return `(${parsed.permission})`
      return ''
    }
    if (e.details?.permission) return `(${e.details.permission})`
  } catch {
    // ignore
  }
  return ''
}

function onOpen(e: ActivityEntry) {
  emit('open', e)
}
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="ndRoot" @keydown.esc="emit('close')">
      <div class="ndBackdrop" @pointerdown="emit('close')" />
      <div class="ndModal" @pointerdown.stop>
        <div class="ndTitle">
          <strong>Notifications</strong>
          <button class="ndBtn" type="button" @click="emit('mark-read')">Mark as read</button>
          <button class="ndX" type="button" @click="emit('close')">✕</button>
        </div>

        <div v-if="sorted.length === 0" class="muted" style="font-size: 12px; padding: 10px 6px">
          No notifications.
        </div>

        <div v-else class="ndList">
          <div v-for="n in sorted" :key="n.id" class="ndItem" role="button" tabindex="0"
            title="Open" @click="onOpen(n)" @keydown.enter.prevent="onOpen(n)">
            <div style="font-size: 13px; font-weight: 600">
              {{ fmtActor(n) }}
              <span class="muted" style="font-weight: 400"> {{ fmtAction(n) }}</span>
              <span class="muted" style="font-weight: 400"> {{ fmtTarget(n) }}</span>
              <span v-if="fmtDetail(n)" class="muted" style="font-weight: 400"> {{ fmtDetail(n) }}</span>
            </div>
            <div class="muted" style="font-size: 12px">{{ n.createdAt }}</div>
          </div>
        </div>

        <div class="muted" style="font-size: 12px; margin-top: 10px; padding: 0 6px">
          Tips: activity log per folder/file ada di panel Details.
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.ndRoot { position: fixed; inset: 0; z-index: 10002; }
.ndBackdrop { position: absolute; inset: 0; background: rgba(0,0,0,0.55); }
.ndModal {
  position: absolute;
  left: 50%;
  top: 10%;
  transform: translateX(-50%);
  width: 760px;
  max-width: calc(100vw - 24px);
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: 14px;
  box-shadow: 0 20px 60px rgba(0,0,0,0.55);
  padding: 12px;
}
.ndTitle { display: flex; align-items: center; gap: 10px; padding: 6px 6px 12px; }
.ndX { margin-left: 0; border: 0; background: transparent; color: var(--muted); cursor: pointer; font-size: 16px; }
.ndBtn {
  margin-left: auto;
  padding: 8px 10px;
  border-radius: 12px;
  border: 1px solid rgba(96,165,250,0.45);
  background: rgba(96,165,250,0.16);
  color: var(--text);
  cursor: pointer;
}
.ndList { padding: 0 6px 6px; max-height: 520px; overflow: auto; }
.ndItem {
  padding: 10px 10px;
  border: 1px solid var(--border2);
  border-radius: 12px;
  background: rgba(255,255,255,0.02);
  margin-bottom: 8px;
  cursor: pointer;
}

.ndItem:hover {
  border-color: var(--border);
  background: rgba(255, 255, 255, 0.035);
}

.ndItem:focus {
  outline: 2px solid rgba(96,165,250,0.35);
  outline-offset: 2px;
}
</style>
