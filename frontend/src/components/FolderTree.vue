<script setup lang="ts">
import { computed } from 'vue'
import type { FolderNode } from '../api'
import FolderTreeNode from './FolderTreeNode.vue'

const props = defineProps<{
  nodes: FolderNode[]
  openIds: Set<number>
  selectedId: number | null
  filterText: string
}>()

const emit = defineEmits<{
  (e: 'toggle', id: number): void
  (e: 'select', id: number): void
  (e: 'context', payload: { id: number; name: string; x: number; y: number }): void
}>()

function matches(node: FolderNode, q: string): boolean {
  if (!q) return true
  const ql = q.toLowerCase()
  if (node.name.toLowerCase().includes(ql)) return true
  return node.children.some((c) => matches(c, q))
}

const visibleNodes = computed(() => {
  const q = props.filterText.trim()
  if (!q) return props.nodes
  return props.nodes.filter((n) => matches(n, q))
})
</script>

<template>
  <div>
    <FolderTreeNode
      v-for="n in visibleNodes"
      :key="n.id"
      :node="n"
      :depth="0"
      :open-ids="openIds"
      :selected-id="selectedId"
      :filter-text="filterText"
      @toggle="emit('toggle', $event)"
      @select="emit('select', $event)"
      @context="emit('context', $event)"
    />
  </div>
</template>
