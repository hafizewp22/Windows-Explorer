<script setup lang="ts">
import { computed } from 'vue'
import type { FolderNode } from '../api'

defineOptions({ name: 'FolderTreeNode' })

const props = defineProps<{
  node: FolderNode
  depth: number
  openIds: Set<number>
  selectedId: number | null
  filterText: string
}>()

const emit = defineEmits<{
  (e: 'toggle', id: number): void
  (e: 'select', id: number): void
  (e: 'context', payload: { id: number; name: string; x: number; y: number }): void
}>()

const hasChildren = computed(() => props.node.children.length > 0)
const isOpen = computed(() => props.openIds.has(props.node.id))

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
  emit('context', { id: props.node.id, name: props.node.name, x: e.clientX, y: e.clientY })
}
</script>

<template>
  <div v-if="isVisible">
    <div
      class="row"
      :class="{ selected: selectedId === node.id }"
      :style="{ paddingLeft: 10 + depth * 16 + 'px' }"
      @click="onSelect"
      @contextmenu="onContextMenu"
    >
      <span
        class="disclosure"
        @click="onToggle"
        :title="hasChildren ? (isOpen ? 'Collapse' : 'Expand') : ''"
      >
        <span v-if="hasChildren">{{ isOpen ? '▾' : '▸' }}</span>
        <span v-else class="muted">•</span>
      </span>
      <span class="icon">📁</span>
      <span>{{ node.name }}</span>
    </div>

    <div v-if="hasChildren && isOpen">
      <FolderTreeNode
        v-for="c in node.children"
        :key="c.id"
        :node="c"
        :depth="depth + 1"
        :open-ids="openIds"
        :selected-id="selectedId"
        :filter-text="filterText"
        @toggle="$emit('toggle', $event)"
        @select="$emit('select', $event)"
      />
    </div>
  </div>
</template>
