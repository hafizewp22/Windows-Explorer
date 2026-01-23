<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  copyFile,
  createFolder,
  deleteFile,
  deleteFolder,
  downloadUrl,
  fetchChildren,
  fetchFileBase64,
  fetchTree,
  moveFile,
  reorderFolder,
  renameFile,
  renameFolder,
  searchAll,
  uploadFile,
  type ChildrenResponse,
  type FileItem,
  type FolderNode,
  type SearchResponse
} from './api'
import FolderTree from './components/FolderTree.vue'
import ContextMenu, { type ContextMenuItem } from './components/ContextMenu.vue'
import Dialog from './components/Dialog.vue'
import { fileTypeIcon } from './fileTypeIcon'

const tree = ref<FolderNode[]>([])
const loadingTree = ref(false)
const treeError = ref<string | null>(null)

const selectedId = ref<number | null>(null)
const openIds = ref(new Set<number>())
const filterText = ref('')

const children = ref<ChildrenResponse | null>(null)
const loadingChildren = ref(false)
const childrenError = ref<string | null>(null)

type Clipboard = { mode: 'copy' | 'cut'; file: FileItem } | null
const clipboard = ref<Clipboard>(null)

type MenuState = {
  open: boolean
  x: number
  y: number
  items: ContextMenuItem[]
}

const menu = ref<MenuState>({ open: false, x: 0, y: 0, items: [] })

function closeMenu() {
  menu.value.open = false
}

function clampMenuPosition(x: number, y: number, items: ContextMenuItem[]) {
  const itemCount = items.filter((i) => i.type !== 'separator').length
  const approxHeight = 14 + itemCount * 34
  const approxWidth = 240
  const maxX = Math.max(8, window.innerWidth - approxWidth - 8)
  const maxY = Math.max(8, window.innerHeight - approxHeight - 8)
  return { x: Math.min(Math.max(8, x), maxX), y: Math.min(Math.max(8, y), maxY) }
}

function openMenuAt(x: number, y: number, items: ContextMenuItem[]) {
  const p = clampMenuPosition(x, y, items)
  menu.value = { open: true, x: p.x, y: p.y, items }
}

const viewerOpen = ref(false)
const viewerTitle = ref('')
const viewerMime = ref('')
const viewerDataUrl = ref<string | null>(null)

type DialogState =
  | { open: false }
  | {
      open: true
      mode: 'confirm' | 'prompt'
      title: string
      message?: string
      okText?: string
      cancelText?: string
      danger?: boolean
      initialValue?: string
      placeholder?: string
      resolve: (value: any) => void
    }

const dialog = ref<DialogState>({ open: false })

function confirmDialog(title: string, message: string, opts?: { okText?: string; danger?: boolean }) {
  return new Promise<boolean>((resolve) => {
    dialog.value = {
      open: true,
      mode: 'confirm',
      title,
      message,
      okText: opts?.okText ?? 'OK',
      cancelText: 'Cancel',
      danger: opts?.danger ?? false,
      resolve
    }
  })
}

function promptDialog(title: string, initialValue: string, opts?: { okText?: string; placeholder?: string }) {
  return new Promise<string | null>((resolve) => {
    dialog.value = {
      open: true,
      mode: 'prompt',
      title,
      message: undefined,
      okText: opts?.okText ?? 'OK',
      cancelText: 'Cancel',
      initialValue,
      placeholder: opts?.placeholder,
      resolve
    }
  })
}

function onDialogOk(value?: string) {
  if (!dialog.value.open) return
  const resolve = dialog.value.resolve
  const mode = dialog.value.mode
  dialog.value = { open: false }
  resolve(mode === 'confirm' ? true : (value ?? ''))
}

function onDialogCancel() {
  if (!dialog.value.open) return
  const resolve = dialog.value.resolve
  const mode = dialog.value.mode
  dialog.value = { open: false }
  resolve(mode === 'confirm' ? false : null)
}

const searchQuery = ref('')
const searchLoading = ref(false)
const searchError = ref<string | null>(null)
const searchResults = ref<SearchResponse | null>(null)
const searchInputEl = ref<HTMLInputElement | null>(null)

let searchTimer: number | null = null

function findFolderName(nodes: FolderNode[], id: number): string | null {
  for (const n of nodes) {
    if (n.id === id) return n.name
    const child = findFolderName(n.children ?? [], id)
    if (child) return child
  }
  return null
}

const selectedFolderName = computed(() => {
  if (selectedId.value === null) return null
  return findFolderName(tree.value, selectedId.value)
})

function findFolderPath(
  nodes: FolderNode[],
  id: number,
  path: Array<{ id: number; name: string }> = []
): Array<{ id: number; name: string }> | null {
  for (const n of nodes) {
    const next = [...path, { id: n.id, name: n.name }]
    if (n.id === id) return next
    const child = findFolderPath(n.children ?? [], id, next)
    if (child) return child
  }
  return null
}

const breadcrumbs = computed(() => {
  if (selectedId.value === null) return [] as Array<{ id: number; name: string }>
  return findFolderPath(tree.value, selectedId.value) ?? []
})

function toggleOpen(id: number) {
  const s = new Set(openIds.value)
  if (s.has(id)) s.delete(id)
  else s.add(id)
  openIds.value = s
}

async function selectFolder(id: number) {
  selectedId.value = id
  children.value = null
  childrenError.value = null
  loadingChildren.value = true
  try {
    children.value = await fetchChildren(id)
  } catch (e: any) {
    childrenError.value = e?.message ?? String(e)
  } finally {
    loadingChildren.value = false
  }
}

async function refreshTree() {
  loadingTree.value = true
  treeError.value = null
  try {
    tree.value = await fetchTree()
  } catch (e: any) {
    treeError.value = e?.message ?? String(e)
  } finally {
    loadingTree.value = false
  }
}

async function onUploadChange(e: Event) {
  const input = e.target as HTMLInputElement
  const f = input.files?.[0]
  if (!f || selectedId.value === null) return

  childrenError.value = null
  try {
    await uploadFile(selectedId.value, f)
    await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  } finally {
    input.value = ''
  }
}

function onCopy(file: FileItem) {
  clipboard.value = { mode: 'copy', file }
}

function onCut(file: FileItem) {
  clipboard.value = { mode: 'cut', file }
}

async function pasteToFolder(folderId: number) {
  if (!clipboard.value) return
  const { mode, file } = clipboard.value
  childrenError.value = null
  try {
    if (mode === 'copy') {
      await copyFile(file.id, folderId)
    } else {
      await moveFile(file.id, folderId)
    }
    clipboard.value = null
    if (selectedId.value === folderId) await selectFolder(folderId)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

async function onPaste() {
  if (selectedId.value === null) return
  await pasteToFolder(selectedId.value)
}

async function onRename(file: FileItem) {
  const next = await promptDialog('Rename file', file.name, { okText: 'Rename' })
  if (!next || next.trim() === file.name) return
  childrenError.value = null
  try {
    await renameFile(file.id, next.trim())
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

async function onDeleteFile(file: FileItem) {
  const ok = await confirmDialog('Delete file', `Delete file "${file.name}"?`, { okText: 'Delete', danger: true })
  if (!ok) return
  childrenError.value = null
  try {
    await deleteFile(file.id)
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

async function onRenameFolderAction(folderId: number, currentName?: string) {
  const next = await promptDialog('Rename folder', currentName ?? '', { okText: 'Rename' })
  if (!next || next.trim() === (currentName ?? '').trim()) return
  childrenError.value = null
  try {
    await renameFolder(folderId, next.trim())
    await refreshTree()
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

async function onDeleteFolderAction(folderId: number, currentName?: string) {
  const label = currentName ? `"${currentName}"` : `#${folderId}`
  const ok = await confirmDialog(
    'Delete folder',
    `Delete folder ${label}?\nThis will also delete all subfolders/files inside.`,
    { okText: 'Delete', danger: true }
  )
  if (!ok) return
  childrenError.value = null
  try {
    await deleteFolder(folderId)
    await refreshTree()
    if (selectedId.value === folderId) {
      selectedId.value = null
      children.value = null
    } else if (selectedId.value !== null) {
      await selectFolder(selectedId.value)
    }
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

async function onCreateFolder() {
  if (selectedId.value === null) return
  await onCreateFolderAt(selectedId.value)
}

async function onCreateFolderAt(parentId: number) {
  const next = await promptDialog('New folder', '', { okText: 'Create', placeholder: 'Folder name' })
  if (!next || !next.trim()) return
  childrenError.value = null
  try {
    await createFolder(parentId, next.trim())
    await refreshTree()
    if (selectedId.value === parentId) await selectFolder(parentId)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

async function onReorderFolder(folderId: number, direction: 'up' | 'down') {
  childrenError.value = null
  try {
    await reorderFolder(folderId, direction)
    await refreshTree()
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

async function onView(file: FileItem) {
  viewerOpen.value = true
  viewerTitle.value = file.name
  viewerMime.value = file.mimeType || 'application/octet-stream'
  viewerDataUrl.value = null
  try {
    const resp = await fetchFileBase64(file.id)
    viewerMime.value = resp.mimeType
    viewerDataUrl.value = `data:${resp.mimeType};base64,${resp.base64}`
  } catch {
    viewerTitle.value = `Failed to load: ${file.name}`
    viewerDataUrl.value = null
  }
}

function closeViewer() {
  viewerOpen.value = false
  viewerTitle.value = ''
  viewerMime.value = ''
  viewerDataUrl.value = null
}

async function runSearch() {
  const raw = searchQuery.value.trim()
  searchError.value = null
  if (!raw) {
    searchResults.value = null
    return
  }

  // Support path-like queries (e.g. movie/horror) by treating separators as term separators.
  const q = raw
    .split(/[\\/]+/g)
    .flatMap((p) => p.split(/\s+/g))
    .map((p) => p.trim())
    .filter(Boolean)
    .join(' ')

  searchLoading.value = true
  try {
    searchResults.value = await searchAll(q, 50)
  } catch (err: any) {
    searchError.value = err?.message ?? String(err)
  } finally {
    searchLoading.value = false
  }
}

onMounted(async () => {
  await refreshTree()
})

watch(
  () => searchQuery.value,
  () => {
    if (searchTimer) window.clearTimeout(searchTimer)
    searchTimer = window.setTimeout(() => {
      void runSearch()
    }, 260)
  }
)

function onGlobalKeydown(e: KeyboardEvent) {
  if (e.ctrlKey && (e.key === 'f' || e.key === 'F')) {
    e.preventDefault()
    searchInputEl.value?.focus()
  }
  if (e.key === 'Escape') closeMenu()
}

onMounted(() => {
  window.addEventListener('keydown', onGlobalKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKeydown)
  if (searchTimer) window.clearTimeout(searchTimer)
})

function buildFolderMenuItems(folder: { id: number; name?: string }): ContextMenuItem[] {
  const items: ContextMenuItem[] = [
    {
      label: 'Open',
      onClick: () => selectFolder(folder.id)
    },
    { type: 'separator' },
    {
      label: 'New folder',
      onClick: () => onCreateFolderAt(folder.id)
    },
    {
      label: clipboard.value ? 'Paste' : 'Paste',
      disabled: !clipboard.value,
      shortcut: 'Ctrl+V',
      onClick: () => pasteToFolder(folder.id)
    },
    { type: 'separator' },
    {
      label: 'Rename',
      shortcut: 'F2',
      onClick: () => onRenameFolderAction(folder.id, folder.name)
    },
    {
      label: 'Delete',
      danger: true,
      shortcut: 'Del',
      onClick: () => onDeleteFolderAction(folder.id, folder.name)
    }
  ]

  return items
}

function openFolderMenuFromPayload(payload: { id: number; name: string; x: number; y: number }) {
  void selectFolder(payload.id)
  openMenuAt(payload.x, payload.y, buildFolderMenuItems({ id: payload.id, name: payload.name }))
}

function openFolderMenuFromEvent(e: MouseEvent, folder: { id: number; name?: string }) {
  void selectFolder(folder.id)
  openMenuAt(e.clientX, e.clientY, buildFolderMenuItems(folder))
}

function openFileContextMenu(e: MouseEvent, file: FileItem) {
  const items: ContextMenuItem[] = [
    {
      label: 'View',
      onClick: () => onView(file)
    },
    {
      label: 'Download',
      onClick: () => {
        const url = downloadUrl(file.id)
        const w = window.open(url, '_blank', 'noopener,noreferrer')
        if (!w) window.location.href = url
      }
    },
    { type: 'separator' },
    {
      label: 'Cut',
      shortcut: 'Ctrl+X',
      onClick: () => onCut(file)
    },
    {
      label: 'Copy',
      shortcut: 'Ctrl+C',
      onClick: () => onCopy(file)
    },
    { type: 'separator' },
    {
      label: 'Rename',
      shortcut: 'F2',
      onClick: () => onRename(file)
    },
    {
      label: 'Delete',
      danger: true,
      shortcut: 'Del',
      onClick: () => onDeleteFile(file)
    }
  ]

  openMenuAt(e.clientX, e.clientY, items)
}

function openContentBlankMenu(e: MouseEvent) {
  if (selectedId.value === null) return

  const items: ContextMenuItem[] = [
    {
      label: 'New folder',
      onClick: () => onCreateFolderAt(selectedId.value!)
    },
    {
      label: 'Paste',
      disabled: !clipboard.value,
      shortcut: 'Ctrl+V',
      onClick: () => pasteToFolder(selectedId.value!)
    },
    { type: 'separator' },
    {
      label: 'Refresh',
      shortcut: 'F5',
      onClick: () => selectFolder(selectedId.value!)
    }
  ]

  openMenuAt(e.clientX, e.clientY, items)
}
</script>

<template>
  <div class="app">
    <div class="topbar">
      <div class="commandBar">
        <div class="cmdGroup">
          <button class="cmdBtn" :disabled="selectedId === null" @click="onCreateFolder" title="New folder">
            New
          </button>
          <button class="cmdBtn" :disabled="!clipboard || selectedId === null" @click="onPaste" title="Paste">
            Paste
          </button>
          <button
            class="cmdBtn"
            :disabled="selectedId === null"
            @click="selectedId !== null && selectFolder(selectedId)"
            title="Refresh"
          >
            Refresh
          </button>
        </div>

        <div class="cmdDivider" />

        <div class="crumbs" :class="{ muted: breadcrumbs.length === 0 }">
          <span v-if="breadcrumbs.length === 0" class="crumbStatic">Home</span>
          <template v-else>
            <button
              v-for="(c, idx) in breadcrumbs"
              :key="c.id"
              class="crumb"
              type="button"
              @click="selectFolder(c.id)"
            >
              <span v-if="idx !== 0" class="crumbSep">›</span>
              {{ c.name }}
            </button>
          </template>
        </div>

        <div style="flex: 1" />

        <div class="searchWrap">
          <input
            ref="searchInputEl"
            class="searchInput"
            v-model="searchQuery"
            placeholder="Search Home (Ctrl+F) — try: movie/horror"
          />
          <span v-if="searchLoading" class="muted" style="font-size: 12px">Searching…</span>
        </div>
      </div>
    </div>

    <div class="shell">
      <div class="panel left">
        <div class="panelTitle">Folders</div>
        <input class="input" v-model="filterText" placeholder="Search folders (optional)…" />

        <div v-if="loadingTree" class="list muted">Loading tree…</div>
        <div v-else-if="treeError" class="list">Error: {{ treeError }}</div>
        <div v-else class="list">
          <FolderTree
            :nodes="tree"
            :open-ids="openIds"
            :selected-id="selectedId"
            :filter-text="filterText"
            @toggle="toggleOpen"
            @select="selectFolder"
            @context="openFolderMenuFromPayload"
          />
        </div>
      </div>

      <div class="panel" @contextmenu.prevent="openContentBlankMenu">
        <div class="panelTitle">Contents</div>

        <div v-if="selectedId === null" class="card muted">
          Select a folder on the left.
        </div>

        <div v-else class="card">
          <div class="row" style="gap: 10px; cursor: default; padding: 0">
            <div style="padding: 6px 0">
              <strong>Folder:</strong>
              <span v-if="selectedFolderName"> {{ selectedFolderName }}</span>
              <span class="muted">#{{ selectedId }}</span>
            </div>
            <div style="flex: 1"></div>
            <button @click="onRenameFolderAction(selectedId, selectedFolderName ?? undefined)">Rename folder</button>
            <button class="danger" @click="onDeleteFolderAction(selectedId, selectedFolderName ?? undefined)">Delete folder</button>
          </div>
          <div class="hr" />

          <div class="row" style="gap: 12px; cursor: default">
            <label class="muted">Upload:</label>
            <input type="file" @change="onUploadChange" />
            <button @click="onCreateFolder">New folder</button>
            <button v-if="clipboard && selectedId !== null" @click="onPaste">
              Paste ({{ clipboard.mode }})
            </button>
            <span v-if="clipboard" class="muted">Clipboard: {{ clipboard.file.name }}</span>
          </div>

          <div v-if="searchError">Search error: {{ searchError }}</div>
          <template v-else-if="searchResults">
            <div class="hr" />
            <div><strong>Search results</strong></div>
            <div class="muted">Folders ({{ searchResults.folders.length }})</div>
            <div v-for="f in searchResults.folders" :key="f.id" class="row" @click="selectFolder(f.id)">
              <span class="icon">📁</span>
              <span>{{ f.name }}</span>
              <span class="muted">#{{ f.id }}</span>
            </div>

            <div class="hr" />
            <div class="muted">Files ({{ searchResults.files.length }})</div>
            <div v-for="fi in searchResults.files" :key="fi.id" class="row" style="gap: 10px">
              <span class="icon">{{ fileTypeIcon(fi.name, fi.mimeType) }}</span>
              <span>{{ fi.name }}</span>
              <span class="muted">{{ fi.sizeBytes }} bytes</span>
              <a :href="downloadUrl(fi.id)" style="margin-left: auto">Download</a>
            </div>
            <div class="hr" />
          </template>

          <div v-if="loadingChildren" class="muted">Loading…</div>
          <div v-else-if="childrenError">Error: {{ childrenError }}</div>

          <template v-else-if="children">
            <div><strong>Subfolders</strong> <span class="muted">({{ (children.folders ?? []).length }})</span></div>
            <div v-if="(children.folders ?? []).length === 0" class="muted">(none)</div>
            <div v-else>
              <div
                v-for="f in (children.folders ?? [])"
                :key="f.id"
                class="row"
                style="gap: 10px"
                @click="selectFolder(f.id)"
                @contextmenu.stop.prevent="openFolderMenuFromEvent($event, { id: f.id, name: f.name })"
              >
                <span class="icon">📁</span>
                <span>{{ f.name }}</span>
                <span class="muted">#{{ f.id }}</span>
                <div style="flex: 1"></div>
                <div class="rowActions">
                  <button @click.stop="onReorderFolder(f.id, 'up')">Up</button>
                  <button @click.stop="onReorderFolder(f.id, 'down')">Down</button>
                  <button @click.stop="onRenameFolderAction(f.id, f.name)">Rename</button>
                  <button class="danger" @click.stop="onDeleteFolderAction(f.id, f.name)">Delete</button>
                </div>
              </div>
            </div>

            <div class="hr" />

            <div><strong>Files</strong> <span class="muted">({{ (children.files ?? []).length }})</span></div>
            <div v-if="(children.files ?? []).length === 0" class="muted">(none)</div>
            <div v-else>
              <div
                v-for="fi in (children.files ?? [])"
                :key="fi.id"
                class="row"
                style="gap: 10px"
                :class="{ cut: clipboard?.mode === 'cut' && clipboard?.file.id === fi.id }"
                @contextmenu.stop.prevent="openFileContextMenu($event, fi)"
              >
                <span class="icon">{{ fileTypeIcon(fi.name, fi.mimeType) }}</span>
                <span>{{ fi.name }}</span>
                <span class="muted">{{ fi.sizeBytes }} bytes</span>
                <span class="muted">{{ fi.mimeType }}</span>
                <div style="flex: 1"></div>
                <div class="rowActions">
                  <button @click="onView(fi)">View</button>
                  <a :href="downloadUrl(fi.id)">Download</a>
                  <button @click="onCopy(fi)">Copy</button>
                  <button @click="onCut(fi)">Cut</button>
                  <button @click="onRename(fi)">Rename</button>
                  <button class="danger" @click="onDeleteFile(fi)">Delete</button>
                </div>
              </div>
            </div>
          </template>
        </div>
      </div>
    </div>

    <ContextMenu :open="menu.open" :x="menu.x" :y="menu.y" :items="menu.items" @close="closeMenu" />

    <Dialog
      :open="dialog.open"
      :mode="dialog.open ? dialog.mode : 'confirm'"
      :title="dialog.open ? dialog.title : ''"
      :message="dialog.open ? dialog.message : undefined"
      :ok-text="dialog.open ? dialog.okText : undefined"
      :cancel-text="dialog.open ? dialog.cancelText : undefined"
      :danger="dialog.open ? dialog.danger : false"
      :initial-value="dialog.open ? dialog.initialValue : ''"
      :placeholder="dialog.open ? dialog.placeholder : undefined"
      @ok="onDialogOk"
      @cancel="onDialogCancel"
    />

    <div
      v-if="viewerOpen"
      style="position: fixed; inset: 0; background: rgba(0,0,0,0.5); display: flex; align-items: center; justify-content: center; padding: 24px"
      @click="closeViewer"
    >
      <div style="width: min(1100px, 95vw); height: min(800px, 90vh); background: white; border-radius: 12px; overflow: hidden" @click.stop>
        <div class="row" style="cursor: default; border-bottom: 1px solid #e5e7eb">
          <strong>{{ viewerTitle }}</strong>
          <span class="muted">{{ viewerMime }}</span>
          <button style="margin-left: auto" @click="closeViewer">Close</button>
        </div>
        <div style="height: calc(100% - 42px)">
          <div v-if="!viewerDataUrl" class="card muted">Loading preview…</div>
          <iframe
            v-else-if="viewerMime.includes('pdf')"
            :src="viewerDataUrl"
            style="width: 100%; height: 100%; border: 0"
          />
          <img
            v-else-if="viewerMime.startsWith('image/')"
            :src="viewerDataUrl"
            style="max-width: 100%; max-height: 100%; display: block; margin: 0 auto"
          />
          <div v-else class="card muted">
            Preview not supported for {{ viewerMime }}. Use Download.
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
