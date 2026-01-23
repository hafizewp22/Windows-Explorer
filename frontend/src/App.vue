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
import FileIcon from './components/FileIcon.vue'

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
const viewerFileId = ref<number | null>(null)

function guessMimeFromExt(ext: string): string {
  switch (ext) {
    case 'mp4':
      return 'video/mp4'
    case 'webm':
      return 'video/webm'
    case 'mov':
      return 'video/quicktime'
    case 'mp3':
      return 'audio/mpeg'
    case 'wav':
      return 'audio/wav'
    case 'ogg':
      return 'audio/ogg'
    case 'm4a':
      return 'audio/mp4'
    default:
      return 'application/octet-stream'
  }
}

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
    suffix?: string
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

function promptDialog(
  title: string,
  initialValue: string,
  opts?: { okText?: string; placeholder?: string; suffix?: string }
) {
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
      suffix: opts?.suffix,
      resolve
    }
  })
}

function splitFileName(name: string): { base: string; ext: string } {
  const i = name.lastIndexOf('.')
  if (i <= 0 || i === name.length - 1) return { base: name, ext: '' }
  return { base: name.slice(0, i), ext: name.slice(i) }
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

const addressInputEl = ref<HTMLInputElement | null>(null)
const addressEditing = ref(false)
const addressPath = ref('')

type ViewMode = 'tiles' | 'content' | 'details'
const viewMode = ref<ViewMode>('content')

type FileTypeFilter = 'all' | 'word' | 'excel' | 'powerpoint' | 'images' | 'videos' | 'pdf'
const fileTypeFilter = ref<FileTypeFilter>('all')

const showDetailsPane = ref(false)
const showPreviewPane = ref(false)

type ThemeMode = 'night' | 'light'
const themeMode = ref<ThemeMode>('night')

const selectedFile = ref<FileItem | null>(null)
const previewLoading = ref(false)
const previewError = ref<string | null>(null)
const previewMime = ref('')
const previewDataUrl = ref<string | null>(null)

const uploadInputEl = ref<HTMLInputElement | null>(null)
const uploadLabel = ref('No file chosen')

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

const selectedFolderPathText = computed(() => {
  if (selectedId.value === null) return ''
  return breadcrumbsToPath(breadcrumbs.value)
})

const selectedFolderCounts = computed(() => {
  const folderCount = (children.value?.folders ?? []).length
  const fileCount = (children.value?.files ?? []).length
  return { folderCount, fileCount }
})

function breadcrumbsToPath(crumbs: Array<{ id: number; name: string }>) {
  if (!crumbs.length) return 'Home'
  return crumbs.map((c) => c.name).join('\\')
}

function normalizeSeg(s: string) {
  return s.trim().replace(/^"|"$/g, '').trim().toLowerCase()
}

function parsePathSegments(input: string) {
  const raw = input.trim()
  if (!raw) return []
  const cleaned = raw.replace(/^home\\?/i, '')
  return cleaned
    .split(/[\\/]+/g)
    .map((s) => s.trim())
    .filter(Boolean)
}

function findFolderIdByPath(nodes: FolderNode[], segments: string[]) {
  if (!segments.length) return null
  let currentNodes = nodes
  let currentId: number | null = null
  for (const seg of segments) {
    const want = normalizeSeg(seg)
    const match = currentNodes.find((n) => normalizeSeg(n.name) === want)
    if (!match) return null
    currentId = match.id
    currentNodes = match.children ?? []
  }
  return currentId
}

async function navigateToPath(input: string) {
  const segments = parsePathSegments(input)
  if (!segments.length) return
  const id = findFolderIdByPath(tree.value, segments)
  if (id === null) {
    childrenError.value = `Path not found: ${input}`
    return
  }
  await selectFolder(id)
}

function folderPathForUrlFromId(id: number) {
  const crumbs = findFolderPath(tree.value, id) ?? []
  return crumbs.map((c) => c.name).join('/')
}

function replaceUrlQuery(params: { folderId?: number | null; fileName?: string | null }) {
  const url = new URL(window.location.href)
  if (params.folderId === null) url.searchParams.delete('folder')
  else if (typeof params.folderId === 'number') url.searchParams.set('folder', folderPathForUrlFromId(params.folderId))

  if (!params.fileName) url.searchParams.delete('file')
  else url.searchParams.set('file', params.fileName)

  const qs = url.searchParams.toString()
  const next = `${url.pathname}${qs ? `?${qs}` : ''}${url.hash}`
  window.history.replaceState({}, '', next)
}

async function openFileInCurrentFolderByName(name: string) {
  const files = children.value?.files ?? []
  const target = files.find((f) => f.name.toLowerCase() === name.toLowerCase())
  if (!target) {
    childrenError.value = `File not found in this folder: ${name}`
    return
  }
  selectFile(target)
  await onView(target)
}

async function applyUrlSelectionFromQuery() {
  const url = new URL(window.location.href)
  const rawFolder = (url.searchParams.get('folder') ?? '').replace(/\+/g, ' ').trim()
  const rawFile = (url.searchParams.get('file') ?? '').replace(/\+/g, ' ').trim()

  if (!rawFolder && !rawFile) return

  let folderPath = rawFolder
  let fileName: string | null = rawFile || null

  // Support: ?file=sub\path\name.ext (relative to ?folder)
  if (fileName) {
    const fileSegs = parsePathSegments(fileName)
    if (fileSegs.length > 1) {
      folderPath = [folderPath, ...fileSegs.slice(0, -1)].filter(Boolean).join('\\')
      fileName = fileSegs[fileSegs.length - 1]
    }
  } else if (folderPath) {
    // Support: ?folder=.../hallo.pdf (treat last segment as file when it looks like one)
    const segs = parsePathSegments(folderPath)
    if (segs.length > 1) {
      const last = segs[segs.length - 1]
      if (last.includes('.')) {
        const folderSegs = segs.slice(0, -1)
        const folderId = findFolderIdByPath(tree.value, folderSegs)
        if (folderId !== null) {
          await selectFolder(folderId)
          await openFileInCurrentFolderByName(last)
          return
        }
      }
    }
  }

  if (folderPath) {
    await navigateToPath(folderPath)
  }

  if (fileName) {
    await openFileInCurrentFolderByName(fileName)
  }
}

function applyTheme(mode: ThemeMode) {
  themeMode.value = mode
  document.documentElement.dataset.theme = mode
  try {
    localStorage.setItem('theme', mode)
  } catch {
    // ignore
  }
}

function toggleTheme() {
  applyTheme(themeMode.value === 'night' ? 'light' : 'night')
}

function beginEditAddress() {
  addressEditing.value = true
  addressPath.value = breadcrumbsToPath(breadcrumbs.value)
  requestAnimationFrame(() => addressInputEl.value?.focus())
}

function endEditAddress(reset = true) {
  addressEditing.value = false
  if (reset) addressPath.value = breadcrumbsToPath(breadcrumbs.value)
}

function toggleOpen(id: number) {
  const s = new Set(openIds.value)
  if (s.has(id)) s.delete(id)
  else s.add(id)
  openIds.value = s
}

async function selectFolder(id: number) {
  selectedId.value = id
  selectedFile.value = null
  previewError.value = null
  previewMime.value = ''
  previewDataUrl.value = null
  if (tree.value.length) replaceUrlQuery({ folderId: id, fileName: null })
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

watch(
  () => breadcrumbs.value,
  (crumbs) => {
    if (!addressEditing.value) addressPath.value = breadcrumbsToPath(crumbs)
  },
  { deep: true }
)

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

  uploadLabel.value = f.name

  childrenError.value = null
  try {
    await uploadFile(selectedId.value, f)
    await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  } finally {
    input.value = ''
    uploadLabel.value = 'No file chosen'
  }
}

function triggerUploadPick() {
  uploadInputEl.value?.click()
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
  const { base, ext } = splitFileName(file.name)
  const nextBase = await promptDialog('Rename file', base, { okText: 'Rename', placeholder: 'File name', suffix: ext })
  if (!nextBase) return

  let cleanedBase = nextBase.trim()
  if (ext && cleanedBase.toLowerCase().endsWith(ext.toLowerCase())) {
    cleanedBase = cleanedBase.slice(0, -ext.length).trimEnd()
  }
  if (!cleanedBase) return

  const nextName = ext ? `${cleanedBase}${ext}` : cleanedBase
  if (nextName === file.name) return
  childrenError.value = null
  try {
    await renameFile(file.id, nextName)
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
    if (selectedFile.value?.id === file.id) selectedFile.value = null
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

function fileExt(name: string) {
  const i = name.lastIndexOf('.')
  return i >= 0 ? name.slice(i + 1).toLowerCase() : ''
}

function matchesFileTypeFilter(file: Pick<FileItem, 'name' | 'mimeType'>) {
  const f = fileTypeFilter.value
  if (f === 'all') return true

  const ext = fileExt(file.name)
  const mime = (file.mimeType ?? '').toLowerCase()

  if (f === 'images') return mime.startsWith('image/') || ['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'svg'].includes(ext)
  if (f === 'videos') return mime.startsWith('video/') || ['mp4', 'mov', 'mkv', 'webm', 'avi'].includes(ext)
  if (f === 'pdf') return mime.includes('pdf') || ext === 'pdf'
  if (f === 'word') return ['doc', 'docx'].includes(ext)
  if (f === 'excel') return ['xls', 'xlsx', 'csv'].includes(ext)
  if (f === 'powerpoint') return ['ppt', 'pptx'].includes(ext)
  return true
}

const visibleChildrenFiles = computed(() => (children.value?.files ?? []).filter((f) => matchesFileTypeFilter(f)))
const visibleSearchFiles = computed(() => (searchResults.value?.files ?? []).filter((f) => matchesFileTypeFilter(f as any)))

function selectFile(file: FileItem) {
  selectedFile.value = file
}

watch(
  () => [selectedFile.value?.id, showPreviewPane.value] as const,
  async () => {
    if (!showPreviewPane.value || !selectedFile.value) {
      previewLoading.value = false
      previewError.value = null
      previewMime.value = ''
      previewDataUrl.value = null
      return
    }

    previewLoading.value = true
    previewError.value = null
    previewMime.value = selectedFile.value.mimeType ?? 'application/octet-stream'
    previewDataUrl.value = null
    try {
      const resp = await fetchFileBase64(selectedFile.value.id)
      previewMime.value = resp.mimeType
      previewDataUrl.value = `data:${resp.mimeType};base64,${resp.base64}`
    } catch (e: any) {
      previewError.value = e?.message ?? String(e)
      previewDataUrl.value = null
    } finally {
      previewLoading.value = false
    }
  }
)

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
  viewerFileId.value = file.id
  if (selectedId.value !== null && tree.value.length) replaceUrlQuery({ folderId: selectedId.value, fileName: file.name })

  const lower = file.name.toLowerCase()
  const ext = lower.includes('.') ? lower.split('.').pop() ?? '' : ''
  const mime = (file.mimeType ?? '').toLowerCase()
  const isVideo = mime.startsWith('video/') || ['mp4', 'mkv', 'avi', 'mov', 'webm'].includes(ext)
  const isAudio = mime.startsWith('audio/') || ['mp3', 'wav', 'flac', 'aac', 'm4a', 'ogg'].includes(ext)
  const isOffice =
    ['doc', 'docx', 'docm', 'xls', 'xlsx', 'xlsm', 'ppt', 'pptx', 'pptm'].includes(ext) ||
    mime.includes('officedocument') ||
    mime.includes('msword') ||
    mime.includes('ms-excel') ||
    mime.includes('ms-powerpoint')

  // Media: stream directly from download endpoint (avoids huge base64 strings).
  if (isVideo || isAudio) {
    if (!mime.startsWith('video/') && !mime.startsWith('audio/')) {
      viewerMime.value = guessMimeFromExt(ext)
    }
    viewerDataUrl.value = downloadUrl(file.id)
    return
  }

  // Office: web preview is not supported without server-side conversion.
  if (isOffice) {
    viewerDataUrl.value = ''
    return
  }

  // Default: use base64 for images/pdf/small types.
  try {
    const resp = await fetchFileBase64(file.id)
    viewerMime.value = resp.mimeType
    viewerDataUrl.value = `data:${resp.mimeType};base64,${resp.base64}`
  } catch {
    viewerTitle.value = `Failed to load: ${file.name}`
    viewerDataUrl.value = ''
  }
}

function closeViewer() {
  viewerOpen.value = false
  viewerTitle.value = ''
  viewerMime.value = ''
  viewerDataUrl.value = null
  viewerFileId.value = null
  if (selectedId.value !== null && tree.value.length) replaceUrlQuery({ folderId: selectedId.value, fileName: null })
}

function openUrl(url: string) {
  const w = window.open(url, '_blank', 'noopener,noreferrer')
  if (!w) window.location.href = url
}

function onFileRowClick(file: FileItem) {
  if (selectedFile.value?.id === file.id) {
    void onView(file)
    return
  }
  selectFile(file)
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
  const saved = (() => {
    try {
      return localStorage.getItem('theme')
    } catch {
      return null
    }
  })()
  if (saved === 'light' || saved === 'night') applyTheme(saved)
  else applyTheme(window.matchMedia?.('(prefers-color-scheme: light)')?.matches ? 'light' : 'night')

  await refreshTree()
  await applyUrlSelectionFromQuery()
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
  if (e.ctrlKey && (e.key === 'l' || e.key === 'L')) {
    e.preventDefault()
    beginEditAddress()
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
    { type: 'separator' },
    {
      label: 'Move up',
      onClick: () => onReorderFolder(folder.id, 'up')
    },
    {
      label: 'Move down',
      onClick: () => onReorderFolder(folder.id, 'down')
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

function openViewMenu(e: MouseEvent) {
  const mk = (mode: ViewMode, label: string): ContextMenuItem => ({
    label: `${viewMode.value === mode ? '• ' : ''}${label}`,
    onClick: () => {
      viewMode.value = mode
    }
  })

  const chk = (checked: boolean, label: string, onClick: () => void): ContextMenuItem => ({
    label: `${checked ? '• ' : ''}${label}`,
    onClick
  })

  const items: ContextMenuItem[] = [
    mk('tiles', 'Tiles'),
    mk('content', 'Content'),
    mk('details', 'Details'),
    { type: 'separator' },
    chk(showDetailsPane.value, 'Details pane', () => {
      showDetailsPane.value = !showDetailsPane.value
    }),
    chk(showPreviewPane.value, 'Preview pane', () => {
      showPreviewPane.value = !showPreviewPane.value
    })
  ]
  const rect = (e.currentTarget as HTMLElement | null)?.getBoundingClientRect?.()
  if (rect) openMenuAt(rect.left, rect.bottom + 8, items)
  else openMenuAt(e.clientX, e.clientY, items)
}

function openFilterMenu(e: MouseEvent) {
  const mk = (t: FileTypeFilter, label: string): ContextMenuItem => ({
    label: `${fileTypeFilter.value === t ? '• ' : ''}${label}`,
    onClick: () => {
      fileTypeFilter.value = t
    }
  })
  const items: ContextMenuItem[] = [
    mk('all', 'All File Types'),
    { type: 'separator' },
    mk('word', 'Word'),
    mk('excel', 'Excel'),
    mk('powerpoint', 'PowerPoint'),
    mk('images', 'Images'),
    mk('videos', 'Videos'),
    mk('pdf', 'PDF')
  ]
  const rect = (e.currentTarget as HTMLElement | null)?.getBoundingClientRect?.()
  if (rect) openMenuAt(rect.left, rect.bottom + 8, items)
  else openMenuAt(e.clientX, e.clientY, items)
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
          <button class="cmdBtn" :disabled="selectedId === null"
            @click="selectedId !== null && selectFolder(selectedId)" title="Refresh">
            Refresh
          </button>
        </div>

        <div class="cmdDivider" />

        <div class="cmdGroup">
          <button class="cmdBtn" type="button" @click="openViewMenu">View</button>
          <button class="cmdBtn" type="button" @click="openFilterMenu">Filter</button>
          <button class="cmdBtn" type="button" @click="toggleTheme"
            :title="themeMode === 'night' ? 'Switch to Light' : 'Switch to Night'">
            Theme: {{ themeMode === 'night' ? 'Night' : 'Light' }}
          </button>
        </div>

        <div class="crumbs" :class="{ muted: breadcrumbs.length === 0, editing: addressEditing }">
          <span v-if="breadcrumbs.length === 0" class="crumbStatic">Home</span>
          <template v-else>
            <button v-for="(c, idx) in breadcrumbs" :key="c.id" class="crumb" type="button" @click="selectFolder(c.id)">
              <span v-if="idx !== 0" class="crumbSep">›</span>
              {{ c.name }}
            </button>
          </template>

          <button v-if="!addressEditing" class="addrOverlayBtn" type="button" @click="beginEditAddress"
            title="Type a path (Ctrl+L)" />
          <input v-else ref="addressInputEl" class="addressInput" v-model="addressPath" spellcheck="false"
            @keydown.enter.prevent="navigateToPath(addressPath).then(() => endEditAddress(false))"
            @keydown.esc.prevent="endEditAddress(true)" @blur="endEditAddress(true)"
            placeholder="Type a path like C:\\Program Files" />
        </div>

        <div style="flex: 1" />

        <div class="searchWrap">
          <input ref="searchInputEl" class="searchInput" v-model="searchQuery"
            placeholder="Search Home (Ctrl+F) — try: movie/horror" />
          <span v-if="searchLoading" class="muted" style="font-size: 12px">Searching…</span>
        </div>
      </div>
    </div>

    <div class="shell" :class="{ hasPane: showDetailsPane || showPreviewPane }">
      <div class="panel left">
        <div class="panelTitle">Folders</div>
        <input class="input" v-model="filterText" placeholder="Search folders (optional)…" />

        <div v-if="loadingTree" class="list muted">Loading tree…</div>
        <div v-else-if="treeError" class="list">Error: {{ treeError }}</div>
        <div v-else class="list">
          <FolderTree :nodes="tree" :open-ids="openIds" :selected-id="selectedId" :filter-text="filterText"
            @toggle="toggleOpen" @select="selectFolder" @context="openFolderMenuFromPayload" />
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
            <button class="danger" @click="onDeleteFolderAction(selectedId, selectedFolderName ?? undefined)">Delete
              folder</button>
          </div>
          <div class="hr" />

          <div class="row" style="gap: 12px; cursor: default; padding: 0; margin-bottom: 8px">
            <span class="muted">Path:</span>
            <span class="muted" style="white-space: nowrap; overflow: hidden; text-overflow: ellipsis">
              {{ selectedFolderPathText }}
            </span>
            <div style="flex: 1"></div>
            <span class="muted">Items:</span>
            <span class="muted">
              {{ selectedFolderCounts.folderCount }} folders, {{ selectedFolderCounts.fileCount }} files
            </span>
          </div>

          <div class="row" style="gap: 12px; cursor: default">
            <label class="muted">Upload:</label>
            <input ref="uploadInputEl" class="fileInput" type="file" @change="onUploadChange" />
            <button type="button" @click="triggerUploadPick">Choose File</button>
            <span class="filePickName muted" :title="uploadLabel">{{ uploadLabel }}</span>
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
            <template v-if="viewMode === 'tiles'">
              <div class="fileGrid">
                <div v-for="fi in visibleSearchFiles" :key="fi.id" class="tile" @click="selectFile(fi as any)"
                  @dblclick="onView(fi as any)" @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                  <div class="tileIcon"><FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="28" /></div>
                  <div class="tileName">{{ fi.name }}</div>
                  <div class="tileMeta muted">{{ fi.sizeBytes }} bytes</div>
                </div>
              </div>
            </template>
            <template v-else-if="viewMode === 'details'">
              <div class="detailsTable">
                <div class="detailsHeader">
                  <div>Name</div>
                  <div style="text-align: right">Size</div>
                  <div>Type</div>
                </div>
                <div v-for="fi in visibleSearchFiles" :key="fi.id" class="detailsRow"
                  :class="{ selected: selectedFile?.id === (fi as any).id }" @click="onFileRowClick(fi as any)"
                  @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                  <div class="detailsName">
                    <span class="icon"><FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" /></span>
                    <button class="nameBtn" type="button" @click.stop="selectFile(fi as any); onView(fi as any)">
                      {{ fi.name }}
                    </button>
                  </div>
                  <div class="muted" style="text-align: right">{{ fi.sizeBytes }} bytes</div>
                  <div class="muted">{{ fi.mimeType }}</div>
                </div>
              </div>
            </template>
            <template v-else>
              <div v-for="fi in visibleSearchFiles" :key="fi.id" class="row" style="gap: 10px"
                :class="{ selected: selectedFile?.id === (fi as any).id }" @click="onFileRowClick(fi as any)"
                @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                <span class="icon"><FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" /></span>
                <button class="nameBtn" type="button" @click.stop="selectFile(fi as any); onView(fi as any)">
                  {{ fi.name }}
                </button>
                <span class="muted">{{ fi.sizeBytes }} bytes</span>
                <span class="muted">{{ fi.mimeType }}</span>
              </div>
            </template>
            <div class="hr"></div>
          </template>

          <div v-if="loadingChildren" class="muted">Loading…</div>
          <div v-else-if="childrenError">Error: {{ childrenError }}</div>

          <template v-else-if="children">
            <div><strong>Subfolders</strong> <span class="muted">({{ (children.folders ?? []).length }})</span></div>
            <div v-if="(children.folders ?? []).length === 0" class="muted">(none)</div>
            <div v-else>
              <div v-for="f in (children.folders ?? [])" :key="f.id" class="row" style="gap: 10px"
                @click="selectFolder(f.id)"
                @contextmenu.stop.prevent="openFolderMenuFromEvent($event, { id: f.id, name: f.name })">
                <span class="icon">📁</span>
                <span>{{ f.name }}</span>
                <span class="muted">#{{ f.id }}</span>
              </div>
            </div>

            <div class="hr" />

            <div><strong>Files</strong> <span class="muted">({{ (children.files ?? []).length }})</span></div>
            <div v-if="(children.files ?? []).length === 0" class="muted">(none)</div>
            <div v-else>
              <template v-if="viewMode === 'tiles'">
                <div class="fileGrid">
                  <div v-for="fi in visibleChildrenFiles" :key="fi.id" class="tile"
                    :class="{ cut: clipboard?.mode === 'cut' && clipboard?.file.id === fi.id }" @click="selectFile(fi)"
                    @dblclick="onView(fi)" @contextmenu.stop.prevent="openFileContextMenu($event, fi)">
                    <div class="tileIcon"><FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="28" /></div>
                    <div class="tileName">{{ fi.name }}</div>
                    <div class="tileMeta muted">{{ fi.sizeBytes }} bytes</div>
                  </div>
                </div>
              </template>
              <template v-else-if="viewMode === 'details'">
                <div class="detailsTable">
                  <div class="detailsHeader">
                    <div>Name</div>
                    <div style="text-align: right">Size</div>
                    <div>Type</div>
                  </div>
                  <div v-for="fi in visibleChildrenFiles" :key="fi.id" class="detailsRow"
                    :class="{ cut: clipboard?.mode === 'cut' && clipboard?.file.id === fi.id, selected: selectedFile?.id === fi.id }"
                    @click="onFileRowClick(fi)" @contextmenu.stop.prevent="openFileContextMenu($event, fi)">
                    <div class="detailsName">
                      <span class="icon"><FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" /></span>
                      <button class="nameBtn" type="button" @click.stop="selectFile(fi); onView(fi)">
                        {{ fi.name }}
                      </button>
                    </div>
                    <div class="muted" style="text-align: right">{{ fi.sizeBytes }} bytes</div>
                    <div class="muted">{{ fi.mimeType }}</div>
                  </div>
                </div>
              </template>
              <template v-else>
                <div v-for="fi in visibleChildrenFiles" :key="fi.id" class="row" style="gap: 10px"
                  :class="{ cut: clipboard?.mode === 'cut' && clipboard?.file.id === fi.id, selected: selectedFile?.id === fi.id }"
                  @click="onFileRowClick(fi)" @contextmenu.stop.prevent="openFileContextMenu($event, fi)">
                  <span class="icon"><FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" /></span>
                  <button class="nameBtn" type="button" @click.stop="selectFile(fi); onView(fi)">
                    {{ fi.name }}
                  </button>
                  <span class="muted">{{ fi.sizeBytes }} bytes</span>
                  <span class="muted">{{ fi.mimeType }}</span>
                </div>
              </template>
            </div>
          </template>
        </div>
      </div>

      <div v-if="showDetailsPane || showPreviewPane" class="panel pane">
        <div class="panelTitle">Pane</div>
        <div class="list">
          <div v-if="!selectedFile && selectedId === null" class="card muted">Select a folder or file to see details/preview.</div>

          <template v-else-if="!selectedFile && selectedId !== null">
            <div v-if="showDetailsPane" class="card">
              <div style="font-weight: 700; margin-bottom: 8px">Folder details</div>
              <div class="muted">Name</div>
              <div style="margin-bottom: 8px">{{ selectedFolderName ?? '(unknown)' }}</div>
              <div class="muted">Path</div>
              <div style="margin-bottom: 8px">{{ selectedFolderPathText }}</div>
              <div class="muted">Items</div>
              <div style="margin-bottom: 8px">
                {{ selectedFolderCounts.folderCount }} folders, {{ selectedFolderCounts.fileCount }} files
              </div>
              <div class="muted">Id</div>
              <div style="margin-bottom: 8px">#{{ selectedId }}</div>
            </div>

            <div v-if="showPreviewPane" class="card">
              <div style="font-weight: 700; margin-bottom: 8px">Preview</div>
              <div class="muted">Preview untuk folder belum tersedia.</div>
            </div>
          </template>

          <template v-else-if="selectedFile">
            <div v-if="showDetailsPane" class="card">
              <div style="font-weight: 700; margin-bottom: 8px">Details</div>
              <div class="muted">Name</div>
              <div style="margin-bottom: 8px">{{ selectedFile.name }}</div>
              <div class="muted">Type</div>
              <div style="margin-bottom: 8px">{{ selectedFile.mimeType }}</div>
              <div class="muted">Size</div>
              <div style="margin-bottom: 8px">{{ selectedFile.sizeBytes }} bytes</div>
              <div class="muted">Id</div>
              <div style="margin-bottom: 8px">#{{ selectedFile.id }}</div>
              <a :href="downloadUrl(selectedFile.id)">Download</a>
            </div>

            <div v-if="showPreviewPane" class="card">
              <div style="font-weight: 700; margin-bottom: 8px">Preview</div>
              <div v-if="previewLoading" class="muted">Loading preview…</div>
              <div v-else-if="previewError" class="muted">{{ previewError }}</div>
              <div v-else-if="!previewDataUrl" class="muted">No preview.</div>
              <iframe v-else-if="previewMime.includes('pdf')" :src="previewDataUrl"
                style="width: 100%; height: 340px; border: 0; border-radius: 10px" />
              <img v-else-if="previewMime.startsWith('image/')" :src="previewDataUrl"
                style="width: 100%; max-height: 340px; object-fit: contain; display: block; border-radius: 10px" />
              <div v-else class="muted">Preview not supported.</div>
            </div>
          </template>

          <template v-else>
            <div class="card muted">Select a folder or file to see details/preview.</div>
          </template>
        </div>
      </div>
    </div>

    <ContextMenu :open="menu.open" :x="menu.x" :y="menu.y" :items="menu.items" @close="closeMenu" />

    <Dialog :open="dialog.open" :mode="dialog.open ? dialog.mode : 'confirm'" :title="dialog.open ? dialog.title : ''"
      :message="dialog.open ? dialog.message : undefined" :ok-text="dialog.open ? dialog.okText : undefined"
      :cancel-text="dialog.open ? dialog.cancelText : undefined" :danger="dialog.open ? dialog.danger : false"
      :initial-value="dialog.open ? dialog.initialValue : ''"
      :placeholder="dialog.open ? dialog.placeholder : undefined" :suffix="dialog.open ? dialog.suffix : undefined"
      @ok="onDialogOk" @cancel="onDialogCancel" />

    <div v-if="viewerOpen" class="viewerRoot" @click="closeViewer">
      <div class="viewerPanel" @click.stop>
        <div class="viewerHeader">
          <strong>{{ viewerTitle }}</strong>
          <span class="muted">{{ viewerMime }}</span>
          <button style="margin-left: auto" @click="closeViewer">Close</button>
        </div>
        <div class="viewerBody">
          <div v-if="viewerDataUrl === null" class="card muted">Loading preview…</div>
          <iframe v-else-if="viewerMime.includes('pdf')" :src="viewerDataUrl" style="width: 100%; height: 100%; border: 0" />
          <img v-else-if="viewerMime.startsWith('image/')" :src="viewerDataUrl"
            style="max-width: 100%; max-height: 100%; display: block; margin: 0 auto" />
          <video v-else-if="viewerMime.startsWith('video/')" :src="viewerDataUrl" controls
            style="width: 100%; height: 100%; background: black" />
          <div v-else-if="viewerMime.startsWith('audio/')" style="padding: 18px">
            <audio :src="viewerDataUrl" controls style="width: 100%" />
          </div>
          <div v-else class="card muted">
            Preview tidak tersedia untuk tipe ini ({{ viewerMime }}).
            <div class="muted" style="margin-top: 6px">
              Untuk Excel/Word/PowerPoint: browser tidak bisa render tanpa konversi di server.
            </div>
            <div style="margin-top: 10px">
              <button v-if="viewerFileId !== null" style="margin-right: 8px"
                @click="openUrl(downloadUrl(viewerFileId))">
                Open
              </button>
              <a v-if="viewerFileId !== null" :href="downloadUrl(viewerFileId)">Download</a>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
