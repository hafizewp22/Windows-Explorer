<script setup lang="ts">
import { computed } from 'vue'
import type { FolderNode } from '../api'
import FolderIcon from './FolderIcon.vue'

defineOptions({ name: 'FolderTreeNode' })

const props = defineProps<{
  node: FolderNode
  depth: number
  openIds: Set<number>
  selectedId: number | null
  filterText: string
  currentUserId?: number | null
  dragActive?: boolean
  dragOverFolderId?: number | null
}>()

const emit = defineEmits<{
  (e: 'toggle', id: number): void
  (e: 'select', id: number): void
  (e: 'context', payload: { id: number; name: string; x: number; y: number }): void
  (e: 'drop', payload: { id: number; ev: DragEvent }): void
  (e: 'dragenter', payload: { id: number }): void
  (e: 'dragstart', payload: { id: number; ev: DragEvent }): void
  (e: 'dragend'): void
}>()

const hasChildren = computed(() => props.node.children.length > 0)
const isOpen = computed(() => props.openIds.has(props.node.id))
const isSharedFromOther = computed(() => {
  const uid = props.currentUserId ?? null
  if (!uid) return false
  return !!props.node.ownerId && props.node.ownerId !== uid
})

function matches(node: FolderNode, q: string): boolean {
  if (!q) return true
  const ql = q.toLowerCase()
  if (node.name.toLowerCase().includes(ql)) return true
  return node.children.some((c) => matches(c, q))
}

const isVisible = computed(() => {
  const q = props.filterText.trim()
  return matches(props.node, q)
})

function onToggle(e: MouseEvent) {
  e.stopPropagation()
  if (hasChildren.value) emit('toggle', props.node.id)
}

function onSelect() {
  emit('select', props.node.id)
}

function onContextMenu(e: MouseEvent) {
  e.preventDefault()
  e.stopPropagation()
  emit('context', { id: props.node.id, name: props.node.name, x: e.clientX, y: e.clientY })
}

function onDrop(ev: DragEvent) {
  ev.preventDefault()
  ev.stopPropagation()
  emit('drop', { id: props.node.id, ev })
}

function onDragEnter(ev: DragEvent) {
  ev.preventDefault()
  emit('dragenter', { id: props.node.id })
}

function onDragStart(ev: DragEvent) {
  ev.stopPropagation()
  emit('dragstart', { id: props.node.id, ev })
}

function onDragEnd() {
  emit('dragend')
}
</script>

<template>
  <div v-if="isVisible">
    <div class="row"
      :class="{ selected: selectedId === node.id, dropTarget: !!dragActive && dragOverFolderId === node.id }"
      :style="{ paddingLeft: 10 + depth * 16 + 'px' }"
      draggable="true"
      @click.left="onSelect" @contextmenu.stop.prevent="onContextMenu"
      @dragstart="onDragStart" @dragend="onDragEnd"
      @dragover.prevent @dragenter.prevent="onDragEnter" @drop="onDrop">
      <span class="disclosure" @click="onToggle" :title="hasChildren ? (isOpen ? 'Collapse' : 'Expand') : ''">
        <span v-if="hasChildren">{{ isOpen ? '▾' : '▸' }}</span>
        <span v-else class="muted">•</span>
      </span>
      <span class="icon"><FolderIcon :size="16" :color="node.color ?? null" /></span>
      <span>{{ node.name }}</span>
      <span v-if="isSharedFromOther" class="badgeSmall" title="Shared with you">Shared</span>
    </div>

    <div v-if="hasChildren && isOpen">
      <FolderTreeNode v-for="c in node.children" :key="c.id" :node="c" :depth="depth + 1" :open-ids="openIds"
        :selected-id="selectedId" :filter-text="filterText" :drag-active="dragActive" :drag-over-folder-id="dragOverFolderId"
        @toggle="$emit('toggle', $event)" @select="$emit('select', $event)" @context="$emit('context', $event)"
        @drop="$emit('drop', $event)" @dragenter="$emit('dragenter', $event)" @dragstart="$emit('dragstart', $event)"
        @dragend="$emit('dragend')" />
    </div>
  </div>
</template>

<style scoped>
.badgeSmall {
  margin-left: auto;
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: rgba(255, 255, 255, 0.03);
  color: var(--muted);
}
</style>
