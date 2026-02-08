<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  loadAuthToken,
  setAuthToken,
  me,
  setFolderColor,
  fetchFileMeta,
  listSharedFiles,
  updateMyPreferences,
  downloadFileBlob,
  listNotifications,
  listFolderComments,
  addFolderComment,
  listFileComments,
  addFileComment,
  listFolderActivity,
  listFileActivity,
  copyFile,
  createFolder,
  deleteFile,
  deleteFolder,
  deleteFilePermanent,
  deleteFolderPermanent,
  fetchChildren,
  fetchFileBase64,
  fetchTreeScoped,
  listTrash,
  moveFolder,
  moveFile,
  reorderFolder,
  renameFile,
  renameFolder,
  restoreFile,
  restoreFileWithConflict,
  restoreFolder,
  restoreFolderWithConflict,
  searchAll,
  uploadFile,
  uploadFileWithProgress,
  uploadZipExtractWithProgress,
  getZipUploadJob,
  RequestTimeoutError,
  type AuthUser,
  type ChildrenResponse,
  type FileItem,
  type FolderNode,
  type SearchResponse,
  type ZipUploadJob,
  type ActivityEntry,
  type CommentItem,
  type TrashFolderItem,
  type TrashFileItem,
  type TrashResponse
} from './api'
import FolderTree from './components/FolderTree.vue'
import ContextMenu, { type ContextMenuItem } from './components/ContextMenu.vue'
import Dialog from './components/Dialog.vue'
import FileIcon from './components/FileIcon.vue'
import FolderIcon from './components/FolderIcon.vue'
import LoginDialog from './components/LoginDialog.vue'
import ShareDialog from './components/ShareDialog.vue'
import NotificationsDialog from './components/NotificationsDialog.vue'
import UploadConflictDialog, { type UploadConflictAction, type UploadConflictChoice, type UploadConflictDecision } from './components/UploadConflictDialog.vue'

type TerminalLine = { kind: 'in' | 'out' | 'err'; text: string }

const authUser = ref<AuthUser | null>(null)
const loginOpen = ref(false)

const notificationsOpen = ref(false)
const notifications = ref<ActivityEntry[]>([])
const notificationsError = ref<string | null>(null)
const notifLastSeenKey = 'notifLastSeen'
const notifLastSeen = ref<string | null>(null)
let notifTimer: number | null = null

function loadNotifLastSeen() {
  try {
    notifLastSeen.value = localStorage.getItem(notifLastSeenKey)
  } catch {
    notifLastSeen.value = null
  }
}

function markNotificationsRead() {
  const now = new Date().toISOString()
  notifLastSeen.value = now
  notifications.value = []
  try {
    localStorage.setItem(notifLastSeenKey, now)
  } catch {
    // ignore
  }
}

const unreadCount = computed(() => notifications.value.length)

const terminalOpen = ref(false)
const terminalInput = ref('')
const terminalLines = ref<TerminalLine[]>([])
const terminalInputEl = ref<HTMLInputElement | null>(null)
const terminalScrollEl = ref<HTMLDivElement | null>(null)
const terminalBusy = ref(false)
const terminalHistory = ref<string[]>([])
const terminalHistoryIndex = ref<number | null>(null)

const terminalPromptText = computed(() => {
  const scope = driveScope.value === 'shared' ? 'Shared' : driveScope.value === 'owned' ? 'MyDrive' : 'Home'
  const path = selectedFolderPathText.value || 'Home'
  return `${scope}:${path}>`
})

function openTerminal() {
  terminalOpen.value = true
  requestAnimationFrame(() => terminalInputEl.value?.focus())
}

function closeTerminal() {
  terminalOpen.value = false
}

function toggleTerminal() {
  if (terminalOpen.value) closeTerminal()
  else openTerminal()
}

function terminalPrint(kind: TerminalLine['kind'], text: string) {
  terminalLines.value = [...terminalLines.value, { kind, text }]
  void nextTick(() => {
    const el = terminalScrollEl.value
    if (el) el.scrollTop = el.scrollHeight
  })
}

function terminalClear() {
  terminalLines.value = []
}

function tokenizeCommand(input: string): string[] {
  const tokens: string[] = []
  const re = /"([^"\\]*(?:\\.[^"\\]*)*)"|(\S+)/g
  let m: RegExpExecArray | null
  while ((m = re.exec(input)) !== null) {
    if (m[1] != null) tokens.push(m[1].replace(/\\"/g, '"'))
    else if (m[2] != null) tokens.push(m[2])
  }
  return tokens
}

function terminalHistoryUp() {
  const hist = terminalHistory.value
  if (!hist.length) return
  if (terminalHistoryIndex.value === null) terminalHistoryIndex.value = hist.length - 1
  else terminalHistoryIndex.value = Math.max(0, terminalHistoryIndex.value - 1)
  terminalInput.value = hist[terminalHistoryIndex.value] ?? ''
  void nextTick(() => terminalInputEl.value?.setSelectionRange(terminalInput.value.length, terminalInput.value.length))
}

function terminalHistoryDown() {
  const hist = terminalHistory.value
  if (!hist.length) return
  if (terminalHistoryIndex.value === null) return
  const next = terminalHistoryIndex.value + 1
  if (next >= hist.length) {
    terminalHistoryIndex.value = null
    terminalInput.value = ''
    return
  }
  terminalHistoryIndex.value = next
  terminalInput.value = hist[next] ?? ''
  void nextTick(() => terminalInputEl.value?.setSelectionRange(terminalInput.value.length, terminalInput.value.length))
}

async function selectRoot() {
  selectedId.value = null
  clearItemSelection()
  previewError.value = null
  previewMime.value = ''
  previewDataUrl.value = null
  if (tree.value.length) replaceUrlQuery({ folderId: null, fileName: null })
  children.value = null
  childrenError.value = null
}

function expandTreeToFolder(folderId: number) {
  const crumbs = findFolderPath(tree.value, folderId) ?? []
  if (!crumbs.length) return
  const s = new Set(openIds.value)
  for (const c of crumbs) s.add(c.id)
  openIds.value = s
}

async function terminalLs() {
  if (driveScope.value === 'trash') {
    terminalPrint('err', 'ls: not available in Trash view')
    return
  }

  if (selectedId.value === null) {
    if (!tree.value.length) {
      terminalPrint('err', 'ls: folder tree not loaded')
      return
    }
    const names = tree.value.map((n) => n.name).sort((a, b) => a.localeCompare(b))
    terminalPrint('out', names.length ? names.join('  ') : '(no folders)')
    return
  }

  if (!children.value || children.value.folderId !== selectedId.value) {
    await refreshCurrentFolderChildren()
  }
  if (childrenError.value) {
    terminalPrint('err', `ls: ${childrenError.value}`)
    return
  }
  const folders = (children.value?.folders ?? []).map((f) => f.name).sort((a, b) => a.localeCompare(b))
  const files = (children.value?.files ?? []).map((f) => f.name).sort((a, b) => a.localeCompare(b))
  const lines: string[] = []
  if (folders.length) lines.push(`[folders] ${folders.join('  ')}`)
  if (files.length) lines.push(`[files] ${files.join('  ')}`)
  terminalPrint('out', lines.length ? lines.join('\n') : '(empty)')
}

async function terminalCd(argRaw: string | undefined) {
  if (driveScope.value === 'trash') {
    terminalPrint('err', 'cd: not available in Trash view')
    return
  }
  const arg = (argRaw ?? '').trim()
  if (!arg) {
    await selectRoot()
    terminalPrint('out', 'Home')
    return
  }
  if (arg === '/' || /^home$/i.test(arg)) {
    await selectRoot()
    terminalPrint('out', 'Home')
    return
  }
  if (arg === '..') {
    const crumbs = breadcrumbs.value
    if (crumbs.length <= 1) {
      await selectRoot()
      terminalPrint('out', 'Home')
      return
    }
    const parent = crumbs[crumbs.length - 2]
    await selectFolder(parent.id)
    expandTreeToFolder(parent.id)
    terminalPrint('out', breadcrumbsToPath(breadcrumbs.value))
    return
  }

  const asNum = Number(arg)
  if (Number.isFinite(asNum) && asNum > 0) {
    await selectFolder(asNum)
    expandTreeToFolder(asNum)
    terminalPrint('out', breadcrumbsToPath(breadcrumbs.value))
    return
  }

  if (/[\\/]/.test(arg)) {
    await navigateToPath(arg)
    if (selectedId.value !== null) expandTreeToFolder(selectedId.value)
    terminalPrint('out', breadcrumbsToPath(breadcrumbs.value))
    return
  }

  const want = normalizeSeg(arg)
  if (selectedId.value === null) {
    const hit = tree.value.find((n) => normalizeSeg(n.name) === want)
    if (!hit) {
      terminalPrint('err', `cd: folder not found: ${arg}`)
      return
    }
    await selectFolder(hit.id)
    expandTreeToFolder(hit.id)
    terminalPrint('out', breadcrumbsToPath(breadcrumbs.value))
    return
  }

  if (!children.value || children.value.folderId !== selectedId.value) {
    await refreshCurrentFolderChildren()
  }
  const hit = (children.value?.folders ?? []).find((f) => normalizeSeg(f.name) === want)
  if (!hit) {
    terminalPrint('err', `cd: folder not found: ${arg}`)
    return
  }
  await selectFolder(hit.id)
  expandTreeToFolder(hit.id)
  terminalPrint('out', breadcrumbsToPath(breadcrumbs.value))
}

async function terminalMkdir(nameRaw: string | undefined) {
  if (driveScope.value === 'trash') {
    terminalPrint('err', 'mkdir: not available in Trash view')
    return
  }
  const name = (nameRaw ?? '').trim()
  if (!name) {
    terminalPrint('err', 'mkdir: missing folder name')
    return
  }
  const parentId = selectedId.value
  const created = await createFolder(parentId, name)
  await refreshTree()
  if (parentId !== null) await refreshCurrentFolderChildren()
  terminalPrint('out', `created folder #${created.id}`)
}

async function runTerminalCommand() {
  if (terminalBusy.value) return
  const raw = terminalInput.value
  const cmdLine = raw.trim()
  terminalInput.value = ''
  terminalHistoryIndex.value = null
  if (!cmdLine) return

  terminalHistory.value = [...terminalHistory.value, cmdLine].slice(-200)
  terminalPrint('in', `${terminalPromptText.value} ${cmdLine}`)

  const tokens = tokenizeCommand(cmdLine)
  const cmd = (tokens[0] ?? '').toLowerCase()
  const rest = tokens.slice(1)

  terminalBusy.value = true
  try {
    if (cmd === 'help' || cmd === '?') {
      terminalPrint('out', [
        'Commands:',
        '  help                 Show this help',
        '  pwd                  Show current folder path',
        '  ls                   List folders/files in current folder',
        '  cd <name|..|/|path>   Change folder (supports \\ or / paths)',
        '  open <...>            Alias for cd',
        '  mkdir <name>          Create folder in current folder',
        '  clear                 Clear terminal output'
      ].join('\n'))
    } else if (cmd === 'clear') {
      terminalClear()
    } else if (cmd === 'pwd') {
      terminalPrint('out', breadcrumbsToPath(breadcrumbs.value))
    } else if (cmd === 'ls' || cmd === 'dir') {
      await terminalLs()
    } else if (cmd === 'cd') {
      await terminalCd(rest.join(' '))
    } else if (cmd === 'open') {
      await terminalCd(rest.join(' '))
    } else if (cmd === 'mkdir') {
      await terminalMkdir(rest.join(' '))
    } else {
      terminalPrint('err', `Unknown command: ${cmd}. Try: help`) 
    }
  } catch (e: any) {
    terminalPrint('err', e?.message ?? String(e))
  } finally {
    terminalBusy.value = false
    requestAnimationFrame(() => terminalInputEl.value?.focus())
  }
}

async function refreshNotifications() {
  if (!authUser.value) return
  notificationsError.value = null
  try {
    const items = await listNotifications({ since: notifLastSeen.value ?? undefined, limit: 50, includeSelf: false })
    // Server returns newest-first; keep as-is.
    notifications.value = items
  } catch (e: any) {
    notificationsError.value = e?.message ?? String(e)
  }
}

async function onOpenNotification(n: ActivityEntry) {
  notificationsOpen.value = false

  if (n.resourceType === 'folder') {
    void selectFolder(n.resourceId)
    return
  }

  if (n.resourceType === 'file') {
    try {
      childrenError.value = null
      const meta = await fetchFileMeta(n.resourceId)
      const folderId = Number((n as any)?.details?.folderId ?? meta.folderId ?? 0)

      if (folderId > 0) {
        await selectFolder(folderId)
      }

      const canBrowseFolder = folderId > 0 && !!children.value && !childrenError.value
      if (canBrowseFolder) {
        const visible = findVisibleFileById(n.resourceId)
        if (visible) selectFile(visible)
        else {
          // File might be filtered out or not in view; still reflect selection by id.
          selectedFileIds.value = new Set([n.resourceId])
          selectedChildFolderIds.value = new Set()
          recomputeSingleSelectionTargets()
        }
        return
      }

      // Fallback: user can access the file but cannot browse the containing folder.
      selectedFileIds.value = new Set([meta.id])
      selectedChildFolderIds.value = new Set()
      selectedChildFolder.value = null
      selectedFile.value = meta
      showDetailsPane.value = true
      showPreviewPane.value = true
    } catch (e: any) {
      childrenError.value = e?.message ?? String(e)
    }
  }
}

const shareOpen = ref(false)
const shareTarget = ref<{ type: 'folder' | 'file'; id: number; title: string } | null>(null)

const folderComments = ref<CommentItem[]>([])
const fileComments = ref<CommentItem[]>([])
const commentText = ref('')
const commentsLoading = ref(false)
const commentsError = ref<string | null>(null)

const folderActivity = ref<ActivityEntry[]>([])
const fileActivity = ref<ActivityEntry[]>([])
const activityLoading = ref(false)
const activityError = ref<string | null>(null)

let sideDataTimer: number | null = null
const SIDE_DATA_POLL_MS = 8000

function formatActivity(a: ActivityEntry): string {
  const d: any = a.details ?? {}
  const name = typeof d?.name === 'string' ? d.name : ''

  switch (a.action) {
    case 'create':
      return `Create ${a.resourceType}${name ? ` "${name}"` : ''}`
    case 'upload':
      return `Upload file${name ? ` "${name}"` : ''}`
    case 'view':
      return `View ${a.resourceType}${name ? ` "${name}"` : ''}`
    case 'rename':
      return `Rename to${name ? ` "${name}"` : ''}`
    case 'move':
      if (a.resourceType === 'folder') {
        const pid = d?.parentId
        return `Move to ${pid === null || pid === undefined ? 'root' : `folder #${pid}`}`
      }
      return `Move to folder #${d?.folderId ?? '?'}`
    case 'copy':
      return `Copy to folder #${d?.folderId ?? '?'}`
    case 'reorder':
      return `Reorder (${d?.direction ?? '?'})`
    case 'share':
      return `Share (${d?.permission ?? '?'}) to user #${d?.targetUserId ?? '?'}`
    case 'unshare':
      return `Unshare from user #${d?.targetUserId ?? '?'}`
    case 'comment':
      return 'Comment'
    case 'trash':
      return `Delete (move to Trash)${name ? `: "${name}"` : ''}`
    case 'restore':
      return `Restore${name ? `: "${name}"` : ''}`
    case 'delete_permanent':
      return `Delete forever${name ? `: "${name}"` : ''}`
    default:
      return a.action
  }
}

function stopSideDataPolling() {
  if (sideDataTimer) {
    window.clearInterval(sideDataTimer)
    sideDataTimer = null
  }
}

function shouldPollSideData() {
  if (!authUser.value) return false
  if (!showDetailsPane.value) return false
  if (selectedFile.value) return true
  if (selectedId.value !== null) return true
  return false
}

async function refreshSideData(opts?: { silent?: boolean }) {
  if (!showDetailsPane.value) return
  const silent = opts?.silent ?? false

  if (!silent) {
    commentsError.value = null
    activityError.value = null
    commentsLoading.value = true
    activityLoading.value = true
  }
  try {
    if (selectedFile.value) {
      fileComments.value = await listFileComments(selectedFile.value.id)
      folderComments.value = []
      fileActivity.value = await listFileActivity(selectedFile.value.id)
      folderActivity.value = []
    } else if (selectedId.value !== null) {
      folderComments.value = await listFolderComments(selectedId.value)
      fileComments.value = []
      folderActivity.value = await listFolderActivity(selectedId.value)
      fileActivity.value = []
    } else {
      folderComments.value = []
      fileComments.value = []
      folderActivity.value = []
      fileActivity.value = []
    }
  } catch (e: any) {
    if (!silent) {
      const msg = e?.message ?? String(e)
      commentsError.value = msg
      activityError.value = msg
    }
  } finally {
    if (!silent) {
      commentsLoading.value = false
      activityLoading.value = false
    }
  }
}

function onRefreshSideDataClick() {
  void refreshSideData({ silent: false })
}

function startSideDataPolling() {
  stopSideDataPolling()
  if (!shouldPollSideData()) return
  // Prime immediately (shows errors/loading only on this first refresh).
  void refreshSideData({ silent: false })
  sideDataTimer = window.setInterval(() => {
    if (!shouldPollSideData()) {
      stopSideDataPolling()
      return
    }
    void refreshSideData({ silent: true })
  }, SIDE_DATA_POLL_MS)
}

async function onAddComment() {
  const body = commentText.value.trim()
  if (!body) return
  try {
    if (selectedFile.value) await addFileComment(selectedFile.value.id, body)
    else if (selectedId.value !== null) await addFolderComment(selectedId.value, body)
    commentText.value = ''
    await refreshSideData()
  } catch (e: any) {
    commentsError.value = e?.message ?? String(e)
  }
}

async function onDownloadAuthed(file: FileItem) {
  const { blob, filename } = await downloadFileBlob(file.id)
  const url = URL.createObjectURL(blob)
  try {
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    a.rel = 'noopener'
    document.body.appendChild(a)
    a.click()
    a.remove()
  } finally {
    URL.revokeObjectURL(url)
  }
}

function openShareForFolder(folderId: number, title: string) {
  shareTarget.value = { type: 'folder', id: folderId, title }
  shareOpen.value = true
}

function openShareForFile(file: FileItem) {
  shareTarget.value = { type: 'file', id: file.id, title: file.name }
  shareOpen.value = true
}

async function refreshMe() {
  try {
    const u = await me()
    authUser.value = u
    if (u.codeColorMode === 'plain' || u.codeColorMode === 'color') {
      viewerCodeColorMode.value = u.codeColorMode
    }
    loginOpen.value = false
  } catch {
    authUser.value = null
    loginOpen.value = true
  }
}

function onLogout() {
  setAuthToken(null)
  authUser.value = null
  if (notifTimer) {
    window.clearInterval(notifTimer)
    notifTimer = null
  }
  stopSideDataPolling()
  notifications.value = []
  notificationsOpen.value = false
  shareOpen.value = false
  shareTarget.value = null
  commentText.value = ''
  folderComments.value = []
  fileComments.value = []
  folderActivity.value = []
  fileActivity.value = []
  sharedFiles.value = null
  sharedFilesError.value = null
  sharedFilesLoading.value = false
  loginOpen.value = true
}

const tree = ref<FolderNode[]>([])
const loadingTree = ref(false)
const treeError = ref<string | null>(null)

type DriveScope = 'all' | 'owned' | 'shared' | 'trash'
const driveScope = ref<DriveScope>('all')

type SharedView = 'folders' | 'files' | 'both'
const sharedView = ref<SharedView>('folders')
const sharedFiles = ref<FileItem[] | null>(null)
const sharedFilesLoading = ref(false)
const sharedFilesError = ref<string | null>(null)

const trash = ref<TrashResponse | null>(null)
const trashLoading = ref(false)
const trashError = ref<string | null>(null)

const selectedId = ref<number | null>(null)
const openIds = ref(new Set<number>())
const filterText = ref('')

const children = ref<ChildrenResponse | null>(null)
const loadingChildren = ref(false)
const childrenError = ref<string | null>(null)

type Clipboard = { mode: 'copy' | 'cut'; fileIds: number[]; folderIds: number[] } | null
const clipboard = ref<Clipboard>(null)

const clipboardLabel = computed(() => {
  if (!clipboard.value) return ''
  const files = clipboard.value.fileIds.length
  const folders = clipboard.value.folderIds.length
  const parts: string[] = []
  if (folders) parts.push(`${folders} folder${folders === 1 ? '' : 's'}`)
  if (files) parts.push(`${files} file${files === 1 ? '' : 's'}`)
  return parts.join(', ')
})

const selectedFileIds = ref<Set<number>>(new Set())
const selectedChildFolderIds = ref<Set<number>>(new Set())

type DragPayload = { fileIds: number[]; folderIds: number[] }
const dragOverFolderId = ref<number | null>(null)
const dragActive = ref(false)
const DRAG_MIME = 'application/x-windows-explorer-items'

function currentDragPayload(): DragPayload {
  return {
    fileIds: Array.from(selectedFileIds.value),
    folderIds: Array.from(selectedChildFolderIds.value)
  }
}

function setDragData(e: DragEvent) {
  const payload = currentDragPayload()
  if (!payload.fileIds.length && !payload.folderIds.length) return

  try {
    e.dataTransfer?.setData(DRAG_MIME, JSON.stringify(payload))
  } catch {
    // ignore
  }
  try {
    e.dataTransfer?.setData('text/plain', JSON.stringify(payload))
  } catch {
    // ignore
  }
  try {
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
  } catch {
    // ignore
  }
  dragActive.value = true
}

function setDragDataForPayload(e: DragEvent, payload: DragPayload) {
  if (!payload.fileIds.length && !payload.folderIds.length) return
  try {
    e.dataTransfer?.setData(DRAG_MIME, JSON.stringify(payload))
  } catch {
    // ignore
  }
  try {
    e.dataTransfer?.setData('text/plain', JSON.stringify(payload))
  } catch {
    // ignore
  }
  try {
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
  } catch {
    // ignore
  }
  dragActive.value = true
}

function parseDragPayload(e: DragEvent): DragPayload | null {
  const dt = e.dataTransfer
  if (!dt) return null
  const raw = dt.getData(DRAG_MIME) || dt.getData('text/plain')
  if (!raw) return null
  try {
    const p: any = JSON.parse(raw)
    const fileIds = Array.isArray(p?.fileIds) ? p.fileIds.map((x: any) => Number(x)).filter((n: number) => Number.isFinite(n) && n > 0) : []
    const folderIds = Array.isArray(p?.folderIds) ? p.folderIds.map((x: any) => Number(x)).filter((n: number) => Number.isFinite(n) && n > 0) : []
    if (!fileIds.length && !folderIds.length) return null
    return { fileIds, folderIds }
  } catch {
    return null
  }
}

async function movePayloadToFolder(targetFolderId: number, payload: DragPayload) {
  if (!Number.isFinite(targetFolderId) || targetFolderId <= 0) return

  // Skip obvious invalid moves.
  const fileIds = payload.fileIds
  const folderIds = payload.folderIds.filter((id) => id !== targetFolderId)

  childrenError.value = null
  try {
    for (const fileId of fileIds) {
      const meta = findVisibleFileById(fileId)
      if (meta && meta.folderId === targetFolderId) continue
      await moveFile(fileId, targetFolderId)
    }
    for (const folderId of folderIds) {
      await moveFolder(folderId, targetFolderId)
    }

    // Refresh lists. Folder moves affect tree.
    if (folderIds.length) await refreshTree()
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  } finally {
    dragOverFolderId.value = null
    dragActive.value = false
  }
}

function onDragEndAny() {
  dragOverFolderId.value = null
  dragActive.value = false
}

function onDragEnterFolder(folderId: number) {
  dragOverFolderId.value = folderId
}

function onDragEnterRoot() {
  dragOverFolderId.value = 0
}

async function movePayloadToRoot(payload: DragPayload) {
  if (payload.fileIds.length) {
    childrenError.value = "Can't move files to root. Drop onto a folder."
    return
  }
  const folderIds = payload.folderIds
  if (!folderIds.length) return

  childrenError.value = null
  try {
    for (const folderId of folderIds) {
      await moveFolder(folderId, null)
    }
    await refreshTree()
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  } finally {
    dragOverFolderId.value = null
    dragActive.value = false
  }
}

function onDropToRoot(e: DragEvent) {
  e.preventDefault()
  e.stopPropagation()
  const payload = parseDragPayload(e)
  if (!payload) return
  void movePayloadToRoot(payload)
}

function onDropToFolder(e: DragEvent, folderId: number) {
  e.preventDefault()
  e.stopPropagation()
  const payload = parseDragPayload(e)
  if (!payload) return
  void movePayloadToFolder(folderId, payload)
}

function isEditableTarget(el: EventTarget | null): boolean {
  const node = el as HTMLElement | null
  if (!node) return false
  const tag = (node.tagName ?? '').toLowerCase()
  if (tag === 'input' || tag === 'textarea' || tag === 'select') return true
  return (node as any).isContentEditable === true
}

function isFileSelected(fileId: number): boolean {
  return selectedFileIds.value.has(fileId)
}

function isChildFolderSelected(folderId: number): boolean {
  return selectedChildFolderIds.value.has(folderId)
}

function selectionCounts() {
  return { files: selectedFileIds.value.size, folders: selectedChildFolderIds.value.size }
}

function clearItemSelection() {
  selectedFileIds.value = new Set()
  selectedChildFolderIds.value = new Set()
  selectedFile.value = null
  selectedChildFolder.value = null
}

function selectAllVisibleItems() {
  // Prefer selecting what's currently displayed.
  if (searchResults.value) {
    selectedChildFolderIds.value = new Set((searchResults.value.folders ?? []).map((f) => f.id))
    selectedFileIds.value = new Set(visibleSearchFiles.value.map((f: any) => f.id))
    recomputeSingleSelectionTargets()
    return
  }

  if (children.value) {
    selectedChildFolderIds.value = new Set((children.value.folders ?? []).map((f) => f.id))
    selectedFileIds.value = new Set(visibleChildrenFiles.value.map((f) => f.id))
    recomputeSingleSelectionTargets()
  }
}

function toggleFileSelection(file: FileItem, nextChecked?: boolean) {
  const next = new Set(selectedFileIds.value)
  const shouldSelect = nextChecked ?? !next.has(file.id)
  if (shouldSelect) next.add(file.id)
  else next.delete(file.id)
  selectedFileIds.value = next
  recomputeSingleSelectionTargets()
}

function toggleChildFolderSelection(folder: { id: number; name: string }, nextChecked?: boolean) {
  const next = new Set(selectedChildFolderIds.value)
  const shouldSelect = nextChecked ?? !next.has(folder.id)
  if (shouldSelect) next.add(folder.id)
  else next.delete(folder.id)
  selectedChildFolderIds.value = next
  recomputeSingleSelectionTargets()
}

function findVisibleFileById(id: number): FileItem | null {
  const fromChildren = children.value?.files ?? []
  const f1 = fromChildren.find((f) => f.id === id)
  if (f1) return f1
  const fromSearch = (searchResults.value?.files ?? []) as any as FileItem[]
  const f2 = fromSearch.find((f) => f.id === id)
  return f2 ?? null
}

function findVisibleChildFolderById(id: number): { id: number; name: string } | null {
  const fromChildren = children.value?.folders ?? []
  const f1 = fromChildren.find((f) => f.id === id)
  if (f1) return { id: f1.id, name: f1.name }
  const fromSearch = searchResults.value?.folders ?? []
  const f2 = fromSearch.find((f) => f.id === id)
  if (f2) return { id: f2.id, name: f2.name }
  return null
}

function recomputeSingleSelectionTargets() {
  if (selectedFileIds.value.size === 1 && selectedChildFolderIds.value.size === 0) {
    const onlyId = Array.from(selectedFileIds.value)[0]
    selectedFile.value = findVisibleFileById(onlyId)
  } else {
    selectedFile.value = null
  }

  if (selectedChildFolderIds.value.size === 1 && selectedFileIds.value.size === 0) {
    const onlyId = Array.from(selectedChildFolderIds.value)[0]
    selectedChildFolder.value = findVisibleChildFolderById(onlyId)
  } else {
    selectedChildFolder.value = null
  }
}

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
  const approxHeight = (() => {
    let h = 14
    for (const it of items) {
      if ((it as any)?.type === 'separator') {
        h += 12
        continue
      }
      if ((it as any)?.type === 'color-palette') {
        const colorCount = Array.isArray((it as any).colors) ? (it as any).colors.length : 0
        const hasClear = !!(it as any).allowClear
        const total = colorCount + (hasClear ? 1 : 0)
        const cols = 7
        const rows = Math.max(1, Math.ceil(total / cols))
        h += 18 /* label */ + rows * 30 /* swatches */ + 16 /* padding */
        continue
      }
      h += 34
    }
    return h
  })()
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
const viewerObjectUrl = ref<string | null>(null)

const viewerIsText = ref(false)
const viewerText = ref('')
const viewerTextNotice = ref<string | null>(null)
type CodeColorMode = 'plain' | 'color'
const viewerCodeColorMode = ref<CodeColorMode>('plain')
const viewerHighlightedHtml = ref('')

const codeColorModeKey = 'codeColorMode'
function loadCodeColorModeFallback() {
  try {
    const v = (localStorage.getItem(codeColorModeKey) ?? '').trim()
    if (v === 'plain' || v === 'color') viewerCodeColorMode.value = v
  } catch {
    // ignore
  }
}

async function saveCodeColorMode(v: CodeColorMode) {
  viewerCodeColorMode.value = v
  try {
    localStorage.setItem(codeColorModeKey, v)
  } catch {
    // ignore
  }

  if (authUser.value) {
    try {
      const updated = await updateMyPreferences({ codeColorMode: v })
      authUser.value = { ...authUser.value, codeColorMode: updated.codeColorMode }
    } catch {
      // ignore (local UI state already updated)
    }
  }
}

type OfficeKind = 'none' | 'xlsx' | 'docx' | 'pptx'
const viewerOfficeKind = ref<OfficeKind>('none')
const viewerOfficeError = ref<string | null>(null)

const viewerXlsxSheets = ref<string[]>([])
const viewerXlsxSheet = ref('')
const viewerXlsxRows = ref<string[][]>([])
const viewerXlsxTrunc = ref<{ rows: boolean; cols: boolean; maxRows: number; maxCols: number } | null>(null)

const viewerDocxHtml = ref('')
const viewerDocxText = ref('')

const viewerPptxLoading = ref(false)
const viewerPptxReady = ref(false)
const viewerPptxResultEl = ref<HTMLElement | null>(null)
const viewerPptxThumbEl = ref<HTMLImageElement | null>(null)
const viewerPptxNotice = ref<string | null>(null)

let viewerXlsxWorkbook: any | null = null

function resetOfficeViewerState() {
  viewerOfficeKind.value = 'none'
  viewerOfficeError.value = null
  viewerXlsxSheets.value = []
  viewerXlsxSheet.value = ''
  viewerXlsxRows.value = []
  viewerXlsxTrunc.value = null
  viewerDocxHtml.value = ''
  viewerDocxText.value = ''
  viewerPptxLoading.value = false
  viewerPptxReady.value = false
  viewerPptxNotice.value = null
  if (viewerPptxResultEl.value) viewerPptxResultEl.value.innerHTML = ''
  viewerXlsxWorkbook = null
}

function resetViewerTextState() {
  viewerIsText.value = false
  viewerText.value = ''
  viewerTextNotice.value = null
  viewerHighlightedHtml.value = ''
}

function isCodeLikeExt(ext: string) {
  const e = ext.toLowerCase()
  return (
    [
      'json',
      'txt',
      'md',
      'log',
      'csv',
      'xml',
      'yaml',
      'yml',
      'ini',
      'env',
      'conf',
      'config',
      'go',
      'js',
      'jsx',
      'ts',
      'tsx',
      'vue',
      'css',
      'html',
      'py',
      'java',
      'c',
      'cc',
      'cpp',
      'h',
      'hpp',
      'cs',
      'sql',
      'ps1',
      'sh',
      'bat'
    ].includes(e)
  )
}

function hljsLangFromExt(ext: string) {
  const e = ext.toLowerCase()
  switch (e) {
    case 'js':
    case 'jsx':
      return 'javascript'
    case 'ts':
    case 'tsx':
      return 'typescript'
    case 'vue':
      return 'xml'
    case 'yml':
    case 'yaml':
      return 'yaml'
    case 'json':
      return 'json'
    case 'ps1':
      return 'powershell'
    case 'sh':
      return 'bash'
    case 'bat':
      return 'dos'
    case 'md':
      return 'markdown'
    case 'html':
      return 'xml'
    case 'xml':
      return 'xml'
    case 'css':
      return 'css'
    case 'go':
      return 'go'
    case 'py':
      return 'python'
    case 'sql':
      return 'sql'
    case 'ini':
    case 'env':
    case 'conf':
      return 'ini'
    default:
      return ''
  }
}

async function updateHighlighted(ext: string) {
  viewerHighlightedHtml.value = ''
  if (!viewerIsText.value) return
  if (viewerCodeColorMode.value !== 'color') return
  try {
    const hljsMod: any = await import('highlight.js')
    const hljs = hljsMod?.default ?? hljsMod

    const lang = hljsLangFromExt(ext)
    if (lang && hljs.getLanguage?.(lang)) {
      viewerHighlightedHtml.value = hljs.highlight(viewerText.value, { language: lang }).value
    } else {
      viewerHighlightedHtml.value = hljs.highlightAuto(viewerText.value).value
    }
  } catch {
    // If highlighting fails, fall back to plain text.
    viewerHighlightedHtml.value = ''
  }
}

function isTextLike(mime: string, ext: string) {
  const m = (mime ?? '').toLowerCase()
  if (m.startsWith('text/')) return true
  if (m.includes('json') || m.includes('xml') || m.includes('yaml') || m.includes('yml')) return true
  return isCodeLikeExt(ext)
}

async function loadTextPreview(file: FileItem, ext: string) {
  resetViewerTextState()
  const MAX_TEXT_BYTES = 1024 * 1024 // 1 MiB

  const { blob, mimeType } = await downloadFileBlob(file.id)
  const slice = blob.size > MAX_TEXT_BYTES ? blob.slice(0, MAX_TEXT_BYTES) : blob
  let text = await slice.text()
  if (blob.size > MAX_TEXT_BYTES) {
    viewerTextNotice.value = `Showing first ${MAX_TEXT_BYTES} bytes (file is ${blob.size} bytes).`
  }

  // Pretty-print JSON when possible.
  const lowerExt = ext.toLowerCase()
  const looksJson = lowerExt === 'json' || (mimeType ?? '').toLowerCase().includes('json')
  if (looksJson) {
    try {
      const parsed = JSON.parse(text)
      text = JSON.stringify(parsed, null, 2)
    } catch {
      // keep raw text
    }
  }

  viewerIsText.value = true
  viewerText.value = text
  viewerMime.value = mimeType || viewerMime.value
  viewerDataUrl.value = ''
  await updateHighlighted(ext)
}

function pptxMimeFromFilename(name: string) {
  const lower = name.toLowerCase()
  if (lower.endsWith('.png')) return 'image/png'
  if (lower.endsWith('.jpg') || lower.endsWith('.jpeg')) return 'image/jpeg'
  if (lower.endsWith('.gif')) return 'image/gif'
  if (lower.endsWith('.bmp')) return 'image/bmp'
  if (lower.endsWith('.svg')) return 'image/svg+xml'
  return 'application/octet-stream'
}

function pptxSlideNumberFromPath(path: string) {
  const m = /slide(\d+)\.xml$/i.exec(path)
  return m ? Number(m[1]) : Number.MAX_SAFE_INTEGER
}

async function renderPptxFallback(arrayBuffer: ArrayBuffer) {
  await nextTick()
  const host = viewerPptxResultEl.value
  if (!host) throw new Error('PPTX preview container is not ready')
  host.innerHTML = ''

  const jszipMod: any = await import('jszip')
  const JSZip = jszipMod?.default ?? jszipMod
  const zip = await JSZip.loadAsync(arrayBuffer)

  const slidePaths = Object.keys(zip.files)
    .filter((p) => /^ppt\/slides\/slide\d+\.xml$/i.test(p))
    .sort((a, b) => pptxSlideNumberFromPath(a) - pptxSlideNumberFromPath(b))

  if (slidePaths.length === 0) {
    host.innerHTML = '<div class="card muted">No slides found in PPTX.</div>'
    viewerPptxReady.value = true
    return
  }

  const parser = new DOMParser()

  for (const slidePath of slidePaths) {
    const slideNum = pptxSlideNumberFromPath(slidePath)
    const slideXml = await zip.file(slidePath).async('text')
    const slideDoc = parser.parseFromString(slideXml, 'application/xml')

    // Relationships for images
    const relPath = slidePath.replace('ppt/slides/', 'ppt/slides/_rels/') + '.rels'
    const relMap = new Map<string, string>()
    if (zip.file(relPath)) {
      try {
        const relXml = await zip.file(relPath).async('text')
        const relDoc = parser.parseFromString(relXml, 'application/xml')
        const rels = Array.from(relDoc.getElementsByTagName('Relationship'))
        for (const r of rels) {
          const id = r.getAttribute('Id')
          const target = r.getAttribute('Target')
          if (id && target) relMap.set(id, target)
        }
      } catch {
        // ignore
      }
    }

    // Extract paragraphs
    const paras = Array.from(slideDoc.getElementsByTagName('a:p'))
      .map((p) =>
        Array.from(p.getElementsByTagName('a:t'))
          .map((t) => (t.textContent ?? '').trim())
          .filter(Boolean)
          .join('')
          .trim()
      )
      .filter(Boolean)

    // Extract images from blip embeds
    const blips = Array.from(slideDoc.getElementsByTagName('a:blip'))
    const imageDataUrls: string[] = []
    for (const b of blips) {
      const rid = b.getAttribute('r:embed')
      if (!rid) continue
      const target = relMap.get(rid)
      if (!target) continue
      // Typically ../media/imageX.png
      let norm = target.replace(/^\.\.\//, '')
      if (!norm.startsWith('ppt/')) norm = 'ppt/' + norm
      const f = zip.file(norm)
      if (!f) continue
      const mime = pptxMimeFromFilename(norm)
      const b64 = await f.async('base64')
      imageDataUrls.push(`data:${mime};base64,${b64}`)
    }

    const slideEl = document.createElement('div')
    slideEl.className = 'pptxSlide'
    slideEl.innerHTML = `
      <div class="pptxSlideHeader">Slide ${Number.isFinite(slideNum) ? slideNum : ''}</div>
    `

    if (imageDataUrls.length) {
      const imgWrap = document.createElement('div')
      imgWrap.className = 'pptxSlideImages'
      for (const src of imageDataUrls) {
        const img = document.createElement('img')
        img.src = src
        img.alt = ''
        img.loading = 'lazy'
        imgWrap.appendChild(img)
      }
      slideEl.appendChild(imgWrap)
    }

    if (paras.length) {
      const textWrap = document.createElement('div')
      textWrap.className = 'pptxSlideText'
      for (const line of paras) {
        const p = document.createElement('div')
        p.className = 'pptxPara'
        p.textContent = line
        textWrap.appendChild(p)
      }
      slideEl.appendChild(textWrap)
    }

    if (!imageDataUrls.length && !paras.length) {
      const empty = document.createElement('div')
      empty.className = 'pptxEmpty'
      empty.textContent = 'No extractable text/images on this slide.'
      slideEl.appendChild(empty)
    }

    host.appendChild(slideEl)
  }

  viewerPptxReady.value = true
}

async function renderPptx(arrayBuffer: ArrayBuffer) {
  viewerPptxLoading.value = true
  viewerPptxReady.value = false
  viewerOfficeError.value = null

  try {
    await nextTick()
    const host = viewerPptxResultEl.value
    if (!host) throw new Error('PPTX preview container is not ready')
    host.innerHTML = ''

    // pptx2html has known crashes with some PPTX themes (e.g. tx1 undefined) and may log errors
    // even when wrapped. To keep UX stable, always use the safe fallback renderer.
    viewerPptxNotice.value = 'Rendered with limited fallback preview.'
    await renderPptxFallback(arrayBuffer)
  } finally {
    viewerPptxLoading.value = false
  }
}

function normalizeTableCell(v: any) {
  if (v === null || v === undefined) return ''
  if (typeof v === 'string') return v
  return String(v)
}

async function renderXlsxSheet(name: string) {
  if (!viewerXlsxWorkbook) return
  const ws = viewerXlsxWorkbook.Sheets?.[name]
  if (!ws) return

  const XLSX: any = await import('xlsx')
  const raw: any[][] = XLSX.utils.sheet_to_json(ws, { header: 1, raw: false, blankrows: false })

  const MAX_ROWS = 200
  const MAX_COLS = 50
  const rowsTrunc = raw.length > MAX_ROWS
  const sliced = raw.slice(0, MAX_ROWS).map((r) => (Array.isArray(r) ? r.slice(0, MAX_COLS) : []))
  const colsTrunc = sliced.some((r) => Array.isArray(r) && r.length > MAX_COLS)

  const rows = sliced.map((r) => (r as any[]).map(normalizeTableCell))
  const maxCols = rows.reduce((m, r) => Math.max(m, r.length), 0)
  for (const r of rows) {
    while (r.length < maxCols) r.push('')
  }

  viewerXlsxRows.value = rows
  viewerXlsxTrunc.value = { rows: rowsTrunc, cols: colsTrunc, maxRows: MAX_ROWS, maxCols: MAX_COLS }
}

async function loadOfficePreview(file: FileItem, ext: string) {
  resetOfficeViewerState()
  viewerDataUrl.value = null

  const lowerExt = ext.toLowerCase()
  const isExcel = ['xls', 'xlsx', 'xlsm', 'csv'].includes(lowerExt)
  const isWord = ['doc', 'docx', 'docm'].includes(lowerExt)
  const isPowerPoint = ['ppt', 'pptx', 'pptm'].includes(lowerExt)

  try {
    const { blob } = await downloadFileBlob(file.id)
    const ab = await blob.arrayBuffer()

    if (isPowerPoint) {
      viewerOfficeKind.value = 'pptx'
      viewerDataUrl.value = ''
      try {
        await renderPptx(ab)
      } catch (e: any) {
        viewerOfficeError.value = e?.message ?? String(e)
      }
      return
    }

    if (isExcel) {
      const XLSX: any = await import('xlsx')
      viewerXlsxWorkbook = XLSX.read(ab, { type: 'array' })
      viewerXlsxSheets.value = Array.isArray(viewerXlsxWorkbook.SheetNames) ? viewerXlsxWorkbook.SheetNames : []
      const first = viewerXlsxSheets.value[0] ?? ''
      viewerXlsxSheet.value = first
      viewerOfficeKind.value = 'xlsx'
      if (first) await renderXlsxSheet(first)
      viewerDataUrl.value = ''
      return
    }

    if (isWord) {
      const mammoth: any = await import('mammoth')
      const res = await mammoth.convertToHtml(
        { arrayBuffer: ab },
        {
          convertImage: mammoth.images.inline(async (element: any) => {
            const base64 = await element.read('base64')
            return { src: `data:${element.contentType};base64,${base64}` }
          })
        }
      )
      viewerDocxHtml.value = (res?.value ?? '').trim()
      // Fallback: sometimes html can be empty if doc is mostly unsupported content.
      try {
        const t = await mammoth.extractRawText({ arrayBuffer: ab })
        viewerDocxText.value = (t?.value ?? '').trim()
      } catch {
        viewerDocxText.value = ''
      }
      viewerOfficeKind.value = 'docx'
      viewerDataUrl.value = ''
      return
    }

    viewerOfficeKind.value = 'none'
    viewerDataUrl.value = ''
  } catch (e: any) {
    viewerOfficeError.value = e?.message ?? String(e)
    viewerOfficeKind.value = isExcel ? 'xlsx' : isWord ? 'docx' : 'none'
    viewerDataUrl.value = ''
  }
}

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

type StoredViewPrefs = {
  v: 1
  viewMode: ViewMode
  fileTypeFilter: FileTypeFilter
  showDetailsPane: boolean
  showPreviewPane: boolean
}

let applyingViewPrefs = false

function isValidViewMode(v: any): v is ViewMode {
  return v === 'tiles' || v === 'content' || v === 'details'
}

function isValidFileTypeFilter(v: any): v is FileTypeFilter {
  return (
    v === 'all' ||
    v === 'word' ||
    v === 'excel' ||
    v === 'powerpoint' ||
    v === 'images' ||
    v === 'videos' ||
    v === 'pdf'
  )
}

function viewPrefsKeyForCurrentContext(): string | null {
  if (driveScope.value === 'trash') return null
  const uid = authUser.value?.id
  if (!uid) return null
  const scope = driveScope.value
  if (searchResults.value) return `viewPrefs:v1:${uid}:${scope}:search`
  if (selectedId.value === null) return null
  return `viewPrefs:v1:${uid}:${scope}:folder:${selectedId.value}`
}

function globalViewPrefsKey(): string | null {
  const uid = authUser.value?.id
  if (!uid) return null
  return `viewPrefs:v1:${uid}:global`
}

function readViewPrefs(key: string): StoredViewPrefs | null {
  try {
    const raw = localStorage.getItem(key)
    if (!raw) return null
    const p: any = JSON.parse(raw)
    if (!p || p.v !== 1) return null
    if (!isValidViewMode(p.viewMode)) return null
    if (!isValidFileTypeFilter(p.fileTypeFilter)) return null
    return {
      v: 1,
      viewMode: p.viewMode,
      fileTypeFilter: p.fileTypeFilter,
      showDetailsPane: !!p.showDetailsPane,
      showPreviewPane: !!p.showPreviewPane
    }
  } catch {
    return null
  }
}

function writeViewPrefs(key: string, prefs: StoredViewPrefs) {
  try {
    localStorage.setItem(key, JSON.stringify(prefs))
  } catch {
    // ignore
  }
}

function snapshotCurrentViewPrefs(): StoredViewPrefs {
  return {
    v: 1,
    viewMode: viewMode.value,
    fileTypeFilter: fileTypeFilter.value,
    showDetailsPane: showDetailsPane.value,
    showPreviewPane: showPreviewPane.value
  }
}

function applyViewPrefs(prefs: StoredViewPrefs) {
  applyingViewPrefs = true
  try {
    viewMode.value = prefs.viewMode
    fileTypeFilter.value = prefs.fileTypeFilter
    showDetailsPane.value = prefs.showDetailsPane
    showPreviewPane.value = prefs.showPreviewPane
  } finally {
    applyingViewPrefs = false
  }
}

function loadViewPrefsForCurrentContext() {
  const k = viewPrefsKeyForCurrentContext()
  if (!k) return
  const own = readViewPrefs(k)
  if (own) {
    applyViewPrefs(own)
    return
  }
  const gk = globalViewPrefsKey()
  if (!gk) return
  const global = readViewPrefs(gk)
  if (global) applyViewPrefs(global)
}

function persistViewPrefsForCurrentContext() {
  if (applyingViewPrefs) return
  const k = viewPrefsKeyForCurrentContext()
  if (!k) return
  const prefs = snapshotCurrentViewPrefs()
  writeViewPrefs(k, prefs)
  const gk = globalViewPrefsKey()
  if (gk) writeViewPrefs(gk, prefs)
}

type ThemeMode = 'night' | 'light'
const themeMode = ref<ThemeMode>('night')

const selectedFile = ref<FileItem | null>(null)
const selectedChildFolder = ref<{ id: number; name: string } | null>(null)
const previewLoading = ref(false)
const previewError = ref<string | null>(null)
const previewMime = ref('')
const previewDataUrl = ref<string | null>(null)

const uploadInputEl = ref<HTMLInputElement | null>(null)
const uploadFolderInputEl = ref<HTMLInputElement | null>(null)
const uploadZipInputEl = ref<HTMLInputElement | null>(null)
const uploadLabel = ref('No file chosen')
const uploadStatus = ref<string | null>(null)
const uploadBusy = ref(false)
let uploadAbort: AbortController | null = null

type NavEntry = { scope: DriveScope; folderId: number | null }
const navBackStack = ref<NavEntry[]>([])
const navForwardStack = ref<NavEntry[]>([])
const navLast = ref<NavEntry | null>(null)
let navApplying = false

const canGoBack = computed(() => navBackStack.value.length > 0)
const canGoForward = computed(() => navForwardStack.value.length > 0)
const canGoUp = computed(() => driveScope.value !== 'trash' && breadcrumbs.value.length > 1)

function currentNavEntry(): NavEntry {
  return { scope: driveScope.value, folderId: selectedId.value }
}

async function applyNavEntry(entry: NavEntry) {
  navApplying = true
  try {
    if (driveScope.value !== entry.scope) {
      await setDriveScope(entry.scope)
    }

    if (entry.scope === 'trash') {
      // Trash view does not use folder navigation.
      return
    }

    if (entry.folderId === null) {
      await selectRoot()
      return
    }

    await selectFolder(entry.folderId)
  } finally {
    navApplying = false
  }
}

async function goBack() {
  const prev = navBackStack.value[navBackStack.value.length - 1]
  if (!prev) return
  const cur = currentNavEntry()
  navBackStack.value = navBackStack.value.slice(0, -1)
  navForwardStack.value = [...navForwardStack.value, cur]
  await applyNavEntry(prev)
}

async function goForward() {
  const next = navForwardStack.value[navForwardStack.value.length - 1]
  if (!next) return
  const cur = currentNavEntry()
  navForwardStack.value = navForwardStack.value.slice(0, -1)
  navBackStack.value = [...navBackStack.value, cur]
  await applyNavEntry(next)
}

async function goUp() {
  if (driveScope.value === 'trash') return
  const crumbs = breadcrumbs.value
  if (crumbs.length <= 1) return
  const parent = crumbs[crumbs.length - 2]
  await selectFolder(parent.id)
  expandTreeToFolder(parent.id)
}

type FolderUploadItem = { file: File; relPath: string }

type UploadProgressStatus = 'pending' | 'uploading' | 'done' | 'error' | 'cancelled'
type UploadProgressItem = {
  name: string
  relPath: string
  sizeBytes: number
  uploadedBytes?: number
  status: UploadProgressStatus
  error?: string
  file?: File
  targetFolderId?: number
}

const uploadProgressOpen = ref(false)
const uploadProgressTarget = ref('My files')
const uploadProgressItems = ref<UploadProgressItem[]>([])
const uploadProgressFooter = ref<string | null>(null)

const uploadProgressTotalBytes = computed(() =>
  uploadProgressItems.value.reduce((sum, it) => sum + (Number.isFinite(it.sizeBytes) ? it.sizeBytes : 0), 0)
)

const uploadProgressUploadedBytes = computed(() => {
  let sum = 0
  for (const it of uploadProgressItems.value) {
    const size = Number.isFinite(it.sizeBytes) ? it.sizeBytes : 0
    if (it.status === 'done') {
      sum += size
      continue
    }
    const up = Number.isFinite(it.uploadedBytes as any) ? Number(it.uploadedBytes) : 0
    sum += Math.max(0, Math.min(size, up))
  }
  return sum
})

const uploadProgressPercent = computed(() => {
  const total = uploadProgressTotalBytes.value
  if (!total) return 0
  return Math.max(0, Math.min(100, Math.floor((uploadProgressUploadedBytes.value / total) * 100)))
})

const uploadProgressDoneCount = computed(
  () => uploadProgressItems.value.filter((it) => it.status === 'done').length
)

const uploadProgressErrorCount = computed(
  () => uploadProgressItems.value.filter((it) => it.status === 'error').length
)

const uploadProgressSummary = computed(() => {
  const total = uploadProgressItems.value.length
  const target = uploadProgressTarget.value

  if (uploadBusy.value) {
    const done = uploadProgressDoneCount.value
    return `Uploading ${done}/${total} items to ${target}`
  }

  if (!total) return `No uploads`
  if (uploadProgressErrorCount.value) return `Uploaded with errors to ${target}`
  return `Uploaded ${total} items to ${target}`
})

const uploadProgressFooterText = computed(() => {
  if (uploadBusy.value) return uploadStatus.value
  return uploadProgressFooter.value
})

const uploadProgressRetryableCount = computed(
  () => uploadProgressItems.value.filter((it) => (it.status === 'error' || it.status === 'cancelled') && !!it.file && typeof it.targetFolderId === 'number').length
)

function parseUploadHttpStatus(msg: string): number | null {
  const m = /\bupload:\s*(\d{3})\b/.exec(msg)
  return m ? Number(m[1]) : null
}

const sleep = (ms: number) => new Promise<void>((resolve) => window.setTimeout(resolve, ms))
const fmtErr = (err: any) => (err?.message ?? String(err))

const createSemaphore = (cap: number) => {
  let available = Math.max(0, cap)
  const queue: Array<(release: () => void) => void> = []
  const acquire = () =>
    new Promise<() => void>((resolve) => {
      const give = () => {
        available--
        resolve(() => {
          available++
          const next = queue.shift()
          if (next) next(give)
        })
      }
      if (available > 0) give()
      else queue.push(give)
    })
  return { acquire }
}

const LARGE_BYTES = 8 * 1024 * 1024
const largeUploadSem = createSemaphore(1)

class UploadConflictCancelled extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'UploadConflictCancelled'
  }
}

const uploadConflictOpen = ref(false)
const uploadConflictFileName = ref('')
const uploadConflictDefault = ref<UploadConflictChoice>('replace')
const uploadConflictAllChoice = ref<UploadConflictChoice | null>(null)
let uploadConflictResolve: ((decision: UploadConflictDecision) => void) | null = null
let uploadConflictQueue: Promise<any> = Promise.resolve()

function enqueueUploadConflict<T>(fn: () => Promise<T>): Promise<T> {
  const p = uploadConflictQueue.then(fn, fn)
  uploadConflictQueue = p.then(
    () => undefined,
    () => undefined
  )
  return p
}

function chooseUploadConflict(fileName: string, defaultChoice: UploadConflictChoice = 'replace') {
  return new Promise<UploadConflictDecision>((resolve) => {
    uploadConflictFileName.value = fileName
    uploadConflictDefault.value = defaultChoice
    uploadConflictOpen.value = true
    uploadConflictResolve = resolve
  })
}

function onUploadConflictChoose(decision: UploadConflictDecision) {
  uploadConflictOpen.value = false
  const resolve = uploadConflictResolve
  uploadConflictResolve = null
  if (decision.applyToAll && decision.action !== 'cancel') {
    uploadConflictAllChoice.value = decision.action
  }
  if (resolve) resolve(decision)
}

function replaceLastPathSegment(relPath: string, last: string) {
  const norm = relPath.replace(/\\/g, '/')
  const parts = norm.split('/').filter(Boolean)
  if (!parts.length) return last
  parts[parts.length - 1] = last
  return parts.join('/')
}

async function uploadFileWithRetry(folderId: number, file: File, signal: AbortSignal): Promise<{ id: number; name?: string }> {
  const maxAttempts = 3
  let releaseLarge: (() => void) | null = null
  try {
    if ((file?.size ?? 0) >= LARGE_BYTES) {
      releaseLarge = await largeUploadSem.acquire()
    }

    for (let attempt = 1; attempt <= maxAttempts; attempt++) {
      if (signal.aborted) throw new DOMException('Aborted', 'AbortError')
      try {
        const decided = uploadConflictAllChoice.value
        const r = await uploadFileWithProgress(folderId, file, {
          signal,
          conflict: decided ?? undefined,
          onProgress: (p) => {
            // optional: callers can override via row-level callback
            if (!p) return
          }
        })
        return r
      } catch (e: any) {
        // Only treat AbortError as a true cancel if the caller's signal is aborted.
        // Internal request timeouts are mapped to RequestTimeoutError and should be retried.
        if (e?.name === 'AbortError' && signal.aborted) throw e
        const msg = fmtErr(e)
        const status = parseUploadHttpStatus(msg)

        // Name conflict: ask the user what to do.
        if (status === 409) {
          const decided = uploadConflictAllChoice.value
          const decision = decided
            ? ({ action: decided, applyToAll: true } satisfies UploadConflictDecision)
            : await enqueueUploadConflict(() => chooseUploadConflict(file.name, 'replace'))

          if (decision.action === 'cancel') throw new UploadConflictCancelled('Skipped due to name conflict.')
          const r = await uploadFileWithProgress(folderId, file, { signal, conflict: decision.action })
          return r
        }

        // Do not retry for non-transient client/permission errors.
        if (status && (status === 400 || status === 401 || status === 403 || status === 404 || status === 409 || status === 413)) {
          throw e
        }
        if (e instanceof RequestTimeoutError) {
          // timeout is transient; retry
        }
        if (attempt >= maxAttempts) throw e

        const isThrottle = status === 429 || /\b429\b/.test(msg)
        const base = isThrottle ? 900 : 350
        const backoff = base * attempt
        const jitter = Math.floor(Math.random() * 220)
        uploadProgressFooter.value = `Retrying failed upload… (attempt ${attempt + 1}/${maxAttempts})`
        await sleep(backoff + jitter)
      }
    }

    throw new Error('Upload failed after retries')
  } finally {
    if (releaseLarge) releaseLarge()
  }
}

async function uploadFileWithRetryAndProgress(
  folderId: number,
  file: File,
  signal: AbortSignal,
  onProgress?: (loaded: number, total?: number) => void
): Promise<{ id: number; name?: string }> {
  const maxAttempts = 3
  let releaseLarge: (() => void) | null = null
  try {
    if ((file?.size ?? 0) >= LARGE_BYTES) {
      releaseLarge = await largeUploadSem.acquire()
    }

    for (let attempt = 1; attempt <= maxAttempts; attempt++) {
      if (signal.aborted) throw new DOMException('Aborted', 'AbortError')
      try {
        const decided = uploadConflictAllChoice.value
        const r = await uploadFileWithProgress(folderId, file, {
          signal,
          conflict: decided ?? undefined,
          onProgress: (p) => onProgress?.(p.loaded, p.total)
        })
        return r
      } catch (e: any) {
        if (e?.name === 'AbortError' && signal.aborted) throw e
        const msg = fmtErr(e)
        const status = parseUploadHttpStatus(msg)

        if (status === 409) {
          const decided = uploadConflictAllChoice.value
          const decision = decided
            ? ({ action: decided, applyToAll: true } satisfies UploadConflictDecision)
            : await enqueueUploadConflict(() => chooseUploadConflict(file.name, 'replace'))

          if (decision.action === 'cancel') throw new UploadConflictCancelled('Skipped due to name conflict.')
          const r = await uploadFileWithProgress(folderId, file, {
            signal,
            conflict: decision.action,
            onProgress: (p) => onProgress?.(p.loaded, p.total)
          })
          return r
        }

        if (status && (status === 400 || status === 401 || status === 403 || status === 404 || status === 409 || status === 413)) {
          throw e
        }
        if (attempt >= maxAttempts) throw e

        const isThrottle = status === 429 || /\b429\b/.test(msg)
        const base = isThrottle ? 900 : 350
        const backoff = base * attempt
        const jitter = Math.floor(Math.random() * 220)
        uploadProgressFooter.value = `Retrying failed upload… (attempt ${attempt + 1}/${maxAttempts})`
        await sleep(backoff + jitter)
      }
    }

    throw new Error('Upload failed after retries')
  } finally {
    if (releaseLarge) releaseLarge()
  }
}

async function retryUploadIndices(indices: number[]) {
  if (uploadBusy.value) return
  uploadConflictAllChoice.value = null
  const unique = Array.from(new Set(indices)).filter((i) => i >= 0 && i < uploadProgressItems.value.length)
  if (!unique.length) return

  const retryable = unique.filter((idx) => {
    const it = uploadProgressItems.value[idx]
    return (it?.status === 'error' || it?.status === 'cancelled') && !!it.file && typeof it.targetFolderId === 'number'
  })
  if (!retryable.length) return

  uploadBusy.value = true
  uploadStatus.value = `Retrying ${retryable.length} item(s)…`
  uploadProgressFooter.value = null

  try {
    uploadAbort?.abort()
    uploadAbort = new AbortController()

    const CONCURRENCY = Math.max(1, Math.min(4, (navigator as any)?.hardwareConcurrency ? Math.floor((navigator as any).hardwareConcurrency / 2) : 4))
    let next = 0
    let done = 0
    let errors = 0

    const worker = async () => {
      while (true) {
        if (uploadAbort?.signal.aborted) throw new DOMException('Aborted', 'AbortError')
        const idx = retryable[next++]
        if (idx == null) return

        const row = uploadProgressItems.value[idx]
        if (!row || !row.file || typeof row.targetFolderId !== 'number') continue

        row.status = 'uploading'
        row.error = undefined
        uploadStatus.value = `Retrying ${done}/${retryable.length}… (${row.name})`

        try {
          const resp = await uploadFileWithRetry(row.targetFolderId, row.file, uploadAbort!.signal)
          if (resp?.name) {
            row.name = resp.name
            row.relPath = replaceLastPathSegment(row.relPath, resp.name)
          }
          row.status = 'done'
        } catch (e: any) {
          if (e?.name === 'AbortError') throw e
          if (e?.name === 'UploadConflictCancelled') {
            row.status = 'cancelled'
            row.error = fmtErr(e)
          } else {
            errors++
            row.status = 'error'
            row.error = fmtErr(e)
          }
        } finally {
          done++
          uploadStatus.value = `Retrying ${done}/${retryable.length}…`
        }
      }
    }

    await Promise.all(Array.from({ length: Math.min(CONCURRENCY, retryable.length) }, () => worker()))

    uploadStatus.value = 'Refreshing…'
    await refreshTree()
    if (selectedId.value !== null) await selectFolder(selectedId.value)
    uploadProgressFooter.value = errors ? `Retry complete with ${errors} error(s).` : 'Retry complete.'
  } catch (err: any) {
    const msg = err?.name === 'AbortError' ? 'Retry cancelled.' : (err?.message ?? String(err))
    uploadProgressFooter.value = msg
  } finally {
    uploadStatus.value = null
    uploadBusy.value = false
    uploadAbort = null
  }
}

function retryUploadItem(idx: number) {
  void retryUploadIndices([idx])
}

function retryAllFailedUploads() {
  const idxs = uploadProgressItems.value.map((_, i) => i)
  void retryUploadIndices(idxs)
}

function displayNameFromRelPath(relPath: string, fallback: string) {
  const parts = relPath.replace(/\\/g, '/').split('/').filter(Boolean)
  return parts[parts.length - 1] ?? fallback
}

function openUploadProgress(targetLabel: string, items: UploadProgressItem[]) {
  uploadProgressTarget.value = targetLabel || 'My files'
  uploadProgressItems.value = items
  uploadProgressFooter.value = null
  uploadProgressOpen.value = true
}

function closeUploadProgress() {
  uploadProgressOpen.value = false
}

let searchTimer: number | null = null

const copyLinkNotice = ref<string | null>(null)
let copyLinkNoticeTimer: number | null = null
const folderZipBusy = ref(false)
const folderZipStatus = ref<string | null>(null)

async function writeClipboardText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    // Fallback for older browsers / blocked permissions
    try {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.left = '-9999px'
      ta.style.top = '0'
      document.body.appendChild(ta)
      ta.focus()
      ta.select()
      const ok = document.execCommand('copy')
      ta.remove()
      return ok
    } catch {
      return false
    }
  }
}

function setCopyLinkNotice(msg: string) {
  copyLinkNotice.value = msg
  if (copyLinkNoticeTimer) window.clearTimeout(copyLinkNoticeTimer)
  copyLinkNoticeTimer = window.setTimeout(() => {
    copyLinkNotice.value = null
    copyLinkNoticeTimer = null
  }, 1800)
}

function buildDeepLinkForCurrentFolder(): string {
  const url = new URL(window.location.href)

  // Preserve existing hash/other params, only update folder/file.
  if (selectedId.value !== null) {
    if (tree.value.length) url.searchParams.set('folder', folderPathForUrlFromId(selectedId.value))
    else url.searchParams.delete('folder')
    url.searchParams.delete('file')
  } else {
    url.searchParams.delete('folder')
    url.searchParams.delete('file')
  }

  const qs = url.searchParams.toString()
  return `${url.origin}${url.pathname}${qs ? `?${qs}` : ''}${url.hash}`
}

async function onCopyFolderLink() {
  const link = buildDeepLinkForCurrentFolder()
  const ok = await writeClipboardText(link)
  setCopyLinkNotice(ok ? 'Link copied' : 'Copy failed')
}

function onShareCurrentFolder() {
  if (driveScope.value === 'trash') return
  if (selectedId.value === null) return
  const title = selectedFolderName.value ?? `Folder #${selectedId.value}`
  openShareForFolder(selectedId.value, title)
}

function sanitizeZipName(name: string): string {
  const trimmed = (name ?? '').trim() || 'untitled'
  return trimmed.replace(/[\\/:*?\"<>|]/g, '_')
}

async function downloadFolderAsZip(folderId: number, folderTitle: string) {
  folderZipBusy.value = true
  folderZipStatus.value = 'Preparing ZIP…'
  try {
    const jszipMod: any = await import('jszip')
    const JSZip = jszipMod?.default ?? jszipMod
    const zip = new JSZip()

    const seen = new Set<number>()
    const rootName = sanitizeZipName(folderTitle)

    const addFolder = async (id: number, prefix: string) => {
      if (seen.has(id)) return
      seen.add(id)

      const ch = await fetchChildren(id)
      const folders = ch.folders ?? []
      const files = ch.files ?? []

      for (const f of folders) {
        folderZipStatus.value = `Scanning: ${prefix}${f.name}`
        await addFolder(f.id, `${prefix}${sanitizeZipName(f.name)}/`)
      }

      for (const file of files) {
        folderZipStatus.value = `Downloading: ${prefix}${file.name}`
        const { blob } = await downloadFileBlob(file.id)
        const buf = await blob.arrayBuffer()
        zip.file(`${prefix}${sanitizeZipName(file.name)}`, buf)
      }
    }

    await addFolder(folderId, `${rootName}/`)
    folderZipStatus.value = 'Compressing…'
    const blob = await zip.generateAsync({ type: 'blob' })

    const url = URL.createObjectURL(blob)
    try {
      const a = document.createElement('a')
      a.href = url
      a.download = `${rootName}.zip`
      a.click()
    } finally {
      URL.revokeObjectURL(url)
    }
  } finally {
    folderZipBusy.value = false
    folderZipStatus.value = null
  }
}

function onDownloadCurrentFolder() {
  if (driveScope.value === 'trash') return
  if (selectedId.value === null) return
  const title = selectedFolderName.value ?? `Folder #${selectedId.value}`
  void downloadFolderAsZip(selectedId.value, title)
}

function onDownloadSelectionZip() {
  if (driveScope.value === 'trash') return
  const counts = selectionCounts()
  if (!counts.files && !counts.folders) return
  void downloadSelectionAsZip()
}

async function downloadSelectionAsZip() {
  folderZipBusy.value = true
  folderZipStatus.value = 'Preparing ZIP…'
  try {
    const jszipMod: any = await import('jszip')
    const JSZip = jszipMod?.default ?? jszipMod
    const zip = new JSZip()

    const rootName = sanitizeZipName(`Selection-${new Date().toISOString().slice(0, 10)}`)
    const rootPrefix = `${rootName}/`
    zip.folder(rootPrefix)

    const usedPaths = new Set<string>()
    usedPaths.add(rootPrefix)

    const splitExt = (filename: string) => {
      const i = filename.lastIndexOf('.')
      if (i <= 0) return { base: filename, ext: '' }
      return { base: filename.slice(0, i), ext: filename.slice(i) }
    }

    const uniquePath = (path: string): string => {
      if (!usedPaths.has(path)) {
        usedPaths.add(path)
        return path
      }

      const isDir = path.endsWith('/')
      const parts = path.split('/').filter((p) => p.length)
      const name = isDir ? parts[parts.length - 1] : parts[parts.length - 1]
      const dir = parts.length > 1 ? parts.slice(0, -1).join('/') + '/' : ''

      if (isDir) {
        let n = 2
        while (true) {
          const candidate = `${dir}${name} (${n})/`
          if (!usedPaths.has(candidate)) {
            usedPaths.add(candidate)
            return candidate
          }
          n++
        }
      }

      const { base, ext } = splitExt(name)
      let n = 2
      while (true) {
        const candidate = `${dir}${base} (${n})${ext}`
        if (!usedPaths.has(candidate)) {
          usedPaths.add(candidate)
          return candidate
        }
        n++
      }
    }

    const seenFolders = new Set<number>()
    const addFolderRecursive = async (folderId: number, prefix: string) => {
      if (seenFolders.has(folderId)) return
      seenFolders.add(folderId)

      zip.folder(prefix)
      const ch = await fetchChildren(folderId)
      const folders = ch.folders ?? []
      const files = ch.files ?? []

      for (const f of folders) {
        const nextPrefix = uniquePath(`${prefix}${sanitizeZipName(f.name)}/`)
        folderZipStatus.value = `Scanning: ${nextPrefix}`
        await addFolderRecursive(f.id, nextPrefix)
      }

      for (const file of files) {
        const targetPath = uniquePath(`${prefix}${sanitizeZipName(file.name)}`)
        folderZipStatus.value = `Downloading: ${targetPath}`
        const { blob } = await downloadFileBlob(file.id)
        const buf = await blob.arrayBuffer()
        zip.file(targetPath, buf)
      }
    }

    // Add selected folders first (keeps structure).
    for (const folderId of Array.from(selectedChildFolderIds.value)) {
      const info = findVisibleChildFolderById(folderId)
      const folderName = sanitizeZipName(info?.name ?? `Folder-${folderId}`)
      const prefix = uniquePath(`${rootPrefix}${folderName}/`)
      await addFolderRecursive(folderId, prefix)
    }

    // Add selected files at root.
    for (const fileId of Array.from(selectedFileIds.value)) {
      const file = findVisibleFileById(fileId)
      if (!file) continue
      const targetPath = uniquePath(`${rootPrefix}${sanitizeZipName(file.name)}`)
      folderZipStatus.value = `Downloading: ${targetPath}`
      const { blob } = await downloadFileBlob(file.id)
      const buf = await blob.arrayBuffer()
      zip.file(targetPath, buf)
    }

    folderZipStatus.value = 'Compressing…'
    const blob = await zip.generateAsync({ type: 'blob' })

    const url = URL.createObjectURL(blob)
    try {
      const a = document.createElement('a')
      a.href = url
      a.download = `${rootName}.zip`
      a.click()
    } finally {
      URL.revokeObjectURL(url)
    }
  } catch (e: any) {
    childrenError.value = e?.message ?? String(e)
  } finally {
    folderZipBusy.value = false
    folderZipStatus.value = null
  }
}

function onChildFolderRowClick(e: MouseEvent, folder: { id: number; name: string }) {
  const toggle = e.ctrlKey || e.metaKey

  if (!toggle) {
    selectedChildFolderIds.value = new Set([folder.id])
    selectedFileIds.value = new Set()
  } else {
    const next = new Set(selectedChildFolderIds.value)
    if (next.has(folder.id)) next.delete(folder.id)
    else next.add(folder.id)
    selectedChildFolderIds.value = next
    // keep file selections when toggling
  }

  recomputeSingleSelectionTargets()
}

function onDragStartChildFolder(e: DragEvent, folder: { id: number; name: string }) {
  // If dragging a non-selected folder, make it the only selection (Google Drive behavior).
  if (!isChildFolderSelected(folder.id)) {
    selectedChildFolderIds.value = new Set([folder.id])
    // keep files if user intentionally selected them? dragging non-selected should focus on it.
    selectedFileIds.value = new Set()
    recomputeSingleSelectionTargets()
  }
  setDragData(e)
}

function onDragStartFile(e: DragEvent, file: FileItem) {
  if (!isFileSelected(file.id)) {
    selectedFileIds.value = new Set([file.id])
    selectedChildFolderIds.value = new Set()
    recomputeSingleSelectionTargets()
  }
  setDragData(e)
}

function openChildFolderContextMenu(e: MouseEvent, folder: { id: number; name: string }) {
  // Right-click selects the item (and keeps multi-selection if already included).
  if (!isChildFolderSelected(folder.id)) {
    selectedChildFolderIds.value = new Set([folder.id])
    selectedFileIds.value = new Set()
    recomputeSingleSelectionTargets()
  }
  openMenuAt(e.clientX, e.clientY, buildFolderMenuItems(folder))
}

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
  clearItemSelection()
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
  () => [driveScope.value, selectedId.value] as const,
  ([scope, folderId]) => {
    const cur: NavEntry = { scope, folderId }
    const prev = navLast.value
    navLast.value = cur
    if (!prev) return
    if (navApplying) return
    if (prev.scope === cur.scope && prev.folderId === cur.folderId) return

    navBackStack.value = [...navBackStack.value, prev]
    if (navBackStack.value.length > 60) navBackStack.value = navBackStack.value.slice(-60)
    navForwardStack.value = []
  }
)

watch(
  () => breadcrumbs.value,
  (crumbs) => {
    if (!addressEditing.value) addressPath.value = breadcrumbsToPath(crumbs)
  },
  { deep: true }
)

function currentTreeScope(): 'all' | 'owned' | 'shared' {
  if (driveScope.value === 'owned') return 'owned'
  if (driveScope.value === 'shared') return 'shared'
  return 'all'
}

async function refreshTree() {
  loadingTree.value = true
  treeError.value = null
  try {
    tree.value = await fetchTreeScoped(currentTreeScope())
  } catch (e: any) {
    treeError.value = e?.message ?? String(e)
  } finally {
    loadingTree.value = false
  }
}

async function refreshSharedFiles() {
  if (!authUser.value) {
    sharedFiles.value = null
    return
  }
  sharedFilesLoading.value = true
  sharedFilesError.value = null
  try {
    sharedFiles.value = await listSharedFiles()
  } catch (e: any) {
    sharedFilesError.value = e?.message ?? String(e)
    sharedFiles.value = null
  } finally {
    sharedFilesLoading.value = false
  }
}

watch(
  () => [driveScope.value, sharedView.value, authUser.value?.id ?? null] as const,
  ([scope, view, uid]) => {
    const want = scope === 'shared' && !!uid && (view === 'files' || view === 'both')
    if (want) {
      void refreshSharedFiles()
    } else {
      sharedFiles.value = null
      sharedFilesError.value = null
      sharedFilesLoading.value = false
    }
  }
)

async function refreshTrash() {
  trashLoading.value = true
  trashError.value = null
  try {
    trash.value = await listTrash(300)
  } catch (e: any) {
    trashError.value = e?.message ?? String(e)
    trash.value = null
  } finally {
    trashLoading.value = false
  }
}

async function setDriveScope(next: DriveScope) {
  if (driveScope.value === next) return
  driveScope.value = next
  closeMenu()

  // Reset selection when switching scopes.
  selectedId.value = null
  clearItemSelection()
  children.value = null
  childrenError.value = null
  searchResults.value = null
  searchError.value = null

  if (next === 'trash') {
    await refreshTrash()
  } else {
    await refreshTree()
  }
}

function selectSharedFile(file: FileItem) {
  selectedFileIds.value = new Set([file.id])
  selectedChildFolderIds.value = new Set()
  selectedFile.value = file
  selectedChildFolder.value = null
}

function onRefreshClick() {
  if (driveScope.value === 'trash') {
    void refreshTrash()
    return
  }
  if (selectedId.value !== null) {
    void selectFolder(selectedId.value)
    return
  }
  void refreshTree()
}

async function onUploadChange(e: Event) {
  const input = e.target as HTMLInputElement
  const f = input.files?.[0]
  if (!f || selectedId.value === null) return

  uploadConflictAllChoice.value = null

  uploadLabel.value = f.name
  uploadBusy.value = true
  uploadStatus.value = 'Uploading…'

  openUploadProgress(selectedFolderName.value ?? 'My files', [
    { name: f.name, relPath: f.name, sizeBytes: f.size ?? 0, status: 'uploading', file: f, targetFolderId: selectedId.value }
  ])

  childrenError.value = null
  try {
    uploadAbort?.abort()
    uploadAbort = new AbortController()
    const resp = await uploadFileWithRetry(selectedId.value, f, uploadAbort.signal)
    if (resp?.name && uploadProgressItems.value[0]) {
      uploadProgressItems.value[0].name = resp.name
      uploadProgressItems.value[0].relPath = resp.name
    }
    if (uploadProgressItems.value[0]) uploadProgressItems.value[0].status = 'done'
    uploadProgressFooter.value = 'Upload complete.'
    await selectFolder(selectedId.value)
  } catch (err: any) {
    const msg = err?.name === 'AbortError' ? 'Upload cancelled.' : (err?.message ?? String(err))
    childrenError.value = msg
    if (uploadProgressItems.value[0]) {
      uploadProgressItems.value[0].status = err?.name === 'AbortError' || err?.name === 'UploadConflictCancelled' ? 'cancelled' : 'error'
      uploadProgressItems.value[0].error = msg
    }
    uploadProgressFooter.value = msg
  } finally {
    input.value = ''
    uploadLabel.value = 'No file chosen'
    uploadStatus.value = null
    uploadBusy.value = false
    uploadAbort = null
  }
}

function triggerUploadPick() {
  uploadInputEl.value?.click()
}

function triggerUploadZipPick() {
  if (uploadBusy.value) return
  uploadZipInputEl.value?.click()
}

async function onUploadZipChange(e: Event) {
  const input = e.target as HTMLInputElement
  const f = input.files?.[0]
  if (!f || selectedId.value === null) return

  uploadLabel.value = f.name
  uploadBusy.value = true
  uploadStatus.value = 'Uploading ZIP…'

  // One-time decision for all conflicts within the ZIP.
  const decision = await enqueueUploadConflict(() => chooseUploadConflict('ZIP contents', 'keep_both'))
  if (decision.action === 'cancel') {
    input.value = ''
    uploadLabel.value = 'No file chosen'
    uploadStatus.value = null
    uploadBusy.value = false
    return
  }

  openUploadProgress(selectedFolderName.value ?? 'My files', [
    { name: f.name, relPath: f.name, sizeBytes: f.size ?? 0, uploadedBytes: 0, status: 'uploading', file: f as any, targetFolderId: selectedId.value }
  ])

  childrenError.value = null
  try {
    uploadAbort?.abort()
    uploadAbort = new AbortController()
    const row = uploadProgressItems.value[0]

    const abortErr = () => {
      const err: any = new Error('aborted')
      err.name = 'AbortError'
      return err
    }

    const sleep = (ms: number, signal: AbortSignal) =>
      new Promise<void>((resolve, reject) => {
        const t = window.setTimeout(resolve, ms)
        const onAbort = () => {
          window.clearTimeout(t)
          reject(abortErr())
        }
        if (signal.aborted) {
          onAbort()
          return
        }
        try {
          signal.addEventListener('abort', onAbort, { once: true })
        } catch {
          // ignore
        }
      })

    const resp = await uploadZipExtractWithProgress(selectedId.value, f, {
      signal: uploadAbort.signal,
      conflict: decision.action,
      onProgress: (p) => {
        if (!row) return
        row.uploadedBytes = p.loaded
        const total = p.total ?? (f.size ?? 0)
        const pct = total ? Math.floor((p.loaded / total) * 100) : null
        if (pct != null && pct >= 100) uploadStatus.value = 'Extracting ZIP…'
        else if (pct != null) uploadStatus.value = `Uploading ZIP… ${pct}%`
        else uploadStatus.value = 'Uploading ZIP…'
      }
    })

    // Poll extraction progress.
    const jobId = resp.jobId
    let lastJob: ZipUploadJob | null = null
    for (;;) {
      if (!uploadAbort || uploadAbort.signal.aborted) throw abortErr()

      const job = await getZipUploadJob(jobId, { signal: uploadAbort.signal })
      lastJob = job

      if (job.status === 'error') {
        throw new Error(job.error ? `ZIP extract failed: ${job.error}` : 'ZIP extract failed')
      }

      if (job.status === 'done') break

      const pct =
        job.totalBytes > 0
          ? Math.floor((job.doneBytes / job.totalBytes) * 100)
          : job.totalEntries > 0
            ? Math.floor((job.doneEntries / job.totalEntries) * 100)
            : null

      const detail =
        job.totalEntries > 0 ? `${job.doneEntries}/${job.totalEntries} entries` : job.totalBytes > 0 ? `${formatBytes(job.doneBytes)} / ${formatBytes(job.totalBytes)}` : ''

      if (job.status === 'queued') uploadStatus.value = 'Queued…'
      else if (pct != null) uploadStatus.value = `Extracting ZIP… ${pct}%`
      else uploadStatus.value = 'Extracting ZIP…'

      uploadProgressFooter.value = detail ? `Extracting… ${detail}` : 'Extracting…'

      await sleep(750, uploadAbort.signal)
    }

    if (uploadProgressItems.value[0]) uploadProgressItems.value[0].status = 'done'
    if (lastJob) uploadProgressFooter.value = `Extracted ${lastJob.filesUploaded} file(s), created ${lastJob.foldersCreated} folder(s).`
    else uploadProgressFooter.value = 'Done.'
    await selectFolder(selectedId.value)
  } catch (err: any) {
    const msg = err?.name === 'AbortError' ? 'Upload cancelled.' : (err?.message ?? String(err))
    childrenError.value = msg
    if (uploadProgressItems.value[0]) {
      uploadProgressItems.value[0].status = err?.name === 'AbortError' ? 'cancelled' : 'error'
      uploadProgressItems.value[0].error = msg
    }
    uploadProgressFooter.value = msg
  } finally {
    input.value = ''
    uploadLabel.value = 'No file chosen'
    uploadStatus.value = null
    uploadBusy.value = false
    uploadAbort = null
  }
}

async function triggerUploadFolderPick() {
  if (uploadBusy.value) return

  const picker = (window as any)?.showDirectoryPicker
  if (typeof picker !== 'function') {
    const ok = await confirmDialog(
      'Choose folder',
      'Your browser does not support the modern folder picker.\n\nUse legacy folder upload instead? (Chrome may show an “Upload X files…” prompt.)',
      { okText: 'Use legacy' }
    )
    if (ok) uploadFolderInputEl.value?.click()
    return
  }

  if (!window.isSecureContext) {
    const ok = await confirmDialog(
      'Choose folder',
      'Folder picker is blocked because this site is not in a secure context.\n\nOpen the app on https:// or on http://localhost (not LAN IP) to avoid the “Upload X files…” browser prompt.\n\nUse legacy folder upload anyway?',
      { okText: 'Use legacy' }
    )
    if (ok) uploadFolderInputEl.value?.click()
    return
  }

  try {
    uploadAbort?.abort()
    uploadAbort = new AbortController()
    uploadBusy.value = true
    uploadStatus.value = 'Picking folder…'

    const dirHandle: any = await picker({ mode: 'read' })
    const rootName = String(dirHandle?.name ?? '').trim() || null

    uploadStatus.value = 'Scanning folder…'
    const items: FolderUploadItem[] = []

    const walk = async (h: any, prefix: string) => {
      if (uploadAbort?.signal.aborted) throw new DOMException('Aborted', 'AbortError')
      // FileSystemDirectoryHandle supports async iteration over entries.
      for await (const [, child] of h.entries()) {
        if (uploadAbort?.signal.aborted) throw new DOMException('Aborted', 'AbortError')
        if (child.kind === 'file') {
          const f: File = await child.getFile()
          const relPath = prefix ? `${prefix}/${f.name}` : f.name
          items.push({ file: f, relPath })
          if (items.length % 50 === 0) uploadStatus.value = `Scanning… (${items.length} files)`
        } else if (child.kind === 'directory') {
          const nextPrefix = prefix ? `${prefix}/${child.name}` : String(child.name)
          await walk(child, nextPrefix)
        }
      }
    }

    const basePrefix = rootName ? rootName : ''
    await walk(dirHandle, basePrefix)
    uploadStatus.value = null
    uploadBusy.value = false

    if (!items.length || selectedId.value === null) return
    await uploadFolderItems(items, selectedId.value, rootName)
  } catch (err: any) {
    // User cancelled picker or aborted.
    if (err?.name === 'AbortError') return

    // Common block reasons in Chrome: NotAllowedError / SecurityError.
    if (err?.name === 'NotAllowedError' || err?.name === 'SecurityError') {
      const ok = await confirmDialog(
        'Choose folder',
        'Chrome blocked the folder picker. This usually happens when the app is not opened on https:// or http://localhost.\n\nTo avoid the “Upload X files…” prompt, reopen the app using localhost/https.\n\nUse legacy folder upload anyway?',
        { okText: 'Use legacy' }
      )
      if (ok) uploadFolderInputEl.value?.click()
      return
    }

    // Unexpected error: offer legacy as an opt-in.
    const ok = await confirmDialog(
      'Choose folder',
      `Folder picker failed (${String(err?.name ?? 'error')}).\n\nUse legacy folder upload instead? (Chrome may show an “Upload X files…” prompt.)`,
      { okText: 'Use legacy' }
    )
    if (ok) uploadFolderInputEl.value?.click()
  } finally {
    uploadStatus.value = null
    uploadBusy.value = false
    uploadAbort = null
  }
}

function normalizePathParts(p: string): string[] {
  return p
    .replace(/\\/g, '/')
    .split('/')
    .map((s) => s.trim())
    .filter(Boolean)
}

async function ensureChildFolder(parentId: number, name: string, cache: Map<number, Map<string, number>>): Promise<number> {
  const trimmed = name.trim()
  if (!trimmed) throw new Error('upload folder: empty folder name')

  const key = normalizeSeg(trimmed)

  let m = cache.get(parentId)
  if (!m) {
    const resp = await fetchChildren(parentId)
    m = new Map((resp.folders ?? []).map((f) => [normalizeSeg(f.name), f.id]))
    cache.set(parentId, m)
  }

  const existing = m.get(key)
  if (existing) return existing

  try {
    const created = await createFolder(parentId, trimmed)
    m.set(key, created.id)
    return created.id
  } catch (e: any) {
    if (isNameConflictError(e)) {
      const resp = await fetchChildren(parentId)
      const hit = (resp.folders ?? []).find((f) => normalizeSeg(f.name) === key)
      if (hit) {
        const mm = cache.get(parentId) ?? new Map<string, number>()
        mm.set(key, hit.id)
        cache.set(parentId, mm)
        return hit.id
      }

      // Conflict but folder not visible in this listing (e.g., soft-deleted item still blocks unique name).
      // Fall back to creating a unique copy name so the upload can continue.
      const newId = await createFolderWithUniqueName(parentId, trimmed)
      const mm = cache.get(parentId) ?? new Map<string, number>()
      mm.set(key, newId)
      cache.set(parentId, mm)
      return newId
    }
    throw e
  }
}

async function onUploadFolderChange(e: Event) {
  const input = e.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  if (!files.length || selectedId.value === null) return

  const rel = (files[0] as any)?.webkitRelativePath as string | undefined
  const rootName = (() => {
    if (!rel) return null
    const parts = normalizePathParts(rel)
    return parts.length ? parts[0] : null
  })()

  const items: FolderUploadItem[] = files.map((f) => ({
    file: f,
    relPath: (((f as any)?.webkitRelativePath as string | undefined) ?? f.name) as string
  }))

  try {
    await uploadFolderItems(items, selectedId.value, rootName)
  } finally {
    input.value = ''
  }
}

async function uploadFolderItems(items: FolderUploadItem[], baseFolderId: number, rootName: string | null) {
  if (!items.length) return

  uploadConflictAllChoice.value = null

  const totalBytes = items.reduce((sum, it) => sum + (Number.isFinite(it.file.size) ? it.file.size : 0), 0)
  const label = rootName ? `Folder: ${rootName} (${items.length} files)` : `Folder upload (${items.length} files)`
  uploadLabel.value = label

  const ok = await confirmDialog(
    'Upload folder',
    `${label}\nTotal size: ${formatBytes(totalBytes)}\n\nTip: On modern Edge/Chrome we use a folder picker (no “Upload X files…” browser prompt). Fallback mode may still show it.`,
    { okText: 'Upload' }
  )
  if (!ok) {
    uploadLabel.value = 'No file chosen'
    return
  }

  uploadBusy.value = true
  uploadStatus.value = `Preparing ${items.length} files…`

  openUploadProgress(selectedFolderName.value ?? 'My files',
    items.map((it) => ({
      name: displayNameFromRelPath(it.relPath, it.file.name),
      relPath: it.relPath,
      sizeBytes: Number.isFinite(it.file.size) ? it.file.size : 0,
      uploadedBytes: 0,
      status: 'pending' as const,
      file: it.file
    }))
  )

  childrenError.value = null
  try {
    uploadAbort?.abort()
    uploadAbort = new AbortController()
    const folderCache = new Map<number, Map<string, number>>()
    const rootFolderId = rootName ? await ensureChildFolder(baseFolderId, rootName, folderCache) : baseFolderId

    type UploadTask = { idx: number; file: File; fileName: string; targetFolderId: number }
    const tasks: UploadTask[] = []

    // Step 1: resolve (and create) all target folders.
    // Build a unique set of folder paths so we don't do N-per-file folder lookups/creates.
    type FolderEntry = { key: string; parentKey: string; name: string }
    const folderEntriesByKey = new Map<string, FolderEntry>()
    const folderIdByKey = new Map<string, number>()
    folderIdByKey.set('', rootFolderId)

    const fileFolderKey: string[] = new Array(items.length).fill('')
    for (let i = 0; i < items.length; i++) {
      if (uploadAbort.signal.aborted) throw new DOMException('Aborted', 'AbortError')
      const it = items[i]
      const parts = normalizePathParts(it.relPath)
      const folders = parts.length >= 2 ? parts.slice(1, -1) : []

      let parentKey = ''
      for (const segRaw of folders) {
        const seg = segRaw.trim()
        if (!seg) continue
        const norm = normalizeSeg(seg)
        const key = parentKey ? `${parentKey}/${norm}` : norm
        if (!folderEntriesByKey.has(key)) {
          folderEntriesByKey.set(key, { key, parentKey, name: seg })
        }
        parentKey = key
      }
      fileFolderKey[i] = parentKey
    }

    const folderEntries = Array.from(folderEntriesByKey.values()).sort(
      (a, b) => a.key.split('/').length - b.key.split('/').length
    )
    let folderDone = 0
    for (const fe of folderEntries) {
      if (uploadAbort.signal.aborted) throw new DOMException('Aborted', 'AbortError')
      const parentId = folderIdByKey.get(fe.parentKey)
      if (typeof parentId !== 'number') throw new Error('upload folder: missing parent folder id')
      const id = await ensureChildFolder(parentId, fe.name, folderCache)
      folderIdByKey.set(fe.key, id)
      folderDone++
      if (folderDone % 25 === 0) uploadStatus.value = `Preparing folders… (${folderDone}/${folderEntries.length})`
    }

    for (let i = 0; i < items.length; i++) {
      const targetKey = fileFolderKey[i]
      const targetFolderId = folderIdByKey.get(targetKey) ?? rootFolderId
      const row = uploadProgressItems.value[i]
      if (row) row.targetFolderId = targetFolderId
      tasks.push({ idx: i, file: items[i].file, fileName: items[i].file.name, targetFolderId })
    }

    // Step 2: upload files with limited concurrency. Many small files are dominated by per-request overhead,
    // so parallelism improves throughput without overwhelming the server.
    const hc = (navigator as any)?.hardwareConcurrency
    const suggested = typeof hc === 'number' && hc > 0 ? Math.ceil(hc / 2) : 6
    const CONCURRENCY = Math.max(2, Math.min(8, suggested))
    let next = 0
    let done = 0
    let errors = 0

    const worker = async () => {
      while (true) {
        if (uploadAbort?.signal.aborted) throw new DOMException('Aborted', 'AbortError')
        const t = tasks[next++]
        if (!t) return

        const row = uploadProgressItems.value[t.idx]
        if (row) {
          row.status = 'uploading'
          row.error = undefined
        }
        uploadStatus.value = `Uploading ${done}/${tasks.length}… (${t.fileName})`

        try {
          const resp = await uploadFileWithRetryAndProgress(t.targetFolderId, t.file, uploadAbort!.signal, (loaded, total) => {
            if (!row) return
            row.uploadedBytes = loaded
            const denom = total ?? row.sizeBytes
            const pct = denom ? Math.floor((loaded / denom) * 100) : null
            if (pct != null) uploadStatus.value = `Uploading ${done}/${tasks.length}… (${pct}%) (${t.fileName})`
          })
          if (resp?.name && row) {
            row.name = resp.name
            row.relPath = replaceLastPathSegment(row.relPath, resp.name)
          }
          if (row) row.status = 'done'
        } catch (e: any) {
          if (e?.name === 'AbortError') throw e
          if (e?.name === 'UploadConflictCancelled') {
            if (row) {
              row.status = 'cancelled'
              row.error = fmtErr(e)
            }
          } else {
            errors++
            if (row) {
              row.status = 'error'
              row.error = fmtErr(e)
            }
          }
        } finally {
          done++
          uploadStatus.value = `Uploading ${done}/${tasks.length}…`
        }
      }
    }

    await Promise.all(Array.from({ length: Math.min(CONCURRENCY, tasks.length) }, () => worker()))

    uploadStatus.value = 'Refreshing…'
    await refreshTree()
    if (selectedId.value !== null) await selectFolder(selectedId.value)

    uploadProgressFooter.value = errors ? `Upload complete with ${errors} error(s).` : 'Upload complete.'
  } catch (err: any) {
    const msg = err?.name === 'AbortError' ? 'Upload cancelled.' : (err?.message ?? String(err))
    childrenError.value = msg

    // Mark any remaining items as cancelled/error for a clearer progress list.
    for (const it of uploadProgressItems.value) {
      if (it.status === 'pending' || it.status === 'uploading') {
        it.status = err?.name === 'AbortError' ? 'cancelled' : 'error'
        it.error = msg
      }
    }
    uploadProgressFooter.value = msg
  } finally {
    uploadStatus.value = null
    uploadBusy.value = false
    uploadLabel.value = 'No file chosen'
    uploadAbort = null
  }
}

function cancelUpload() {
  uploadAbort?.abort()
}

function onCopySelection() {
  const fileIds = Array.from(selectedFileIds.value)
  const folderIds = Array.from(selectedChildFolderIds.value)
  if (!fileIds.length && !folderIds.length) return
  clipboard.value = { mode: 'copy', fileIds, folderIds }
}

function onCutSelection() {
  const fileIds = Array.from(selectedFileIds.value)
  const folderIds = Array.from(selectedChildFolderIds.value)
  if (!fileIds.length && !folderIds.length) return
  clipboard.value = { mode: 'cut', fileIds, folderIds }
}

function isFileCut(fileId: number): boolean {
  return clipboard.value?.mode === 'cut' && (clipboard.value?.fileIds ?? []).includes(fileId)
}

function isFolderCut(folderId: number): boolean {
  return clipboard.value?.mode === 'cut' && (clipboard.value?.folderIds ?? []).includes(folderId)
}

function isNameConflictError(err: unknown): boolean {
  const msg = (err as any)?.message ?? ''
  return typeof msg === 'string' && msg.includes(': 409')
}

async function createFolderWithUniqueName(parentId: number, desiredName: string): Promise<number> {
  const base = desiredName.trim() || 'New folder'
  const candidates: string[] = [base, `${base} (copy)`]
  for (let i = 2; i <= 50; i++) candidates.push(`${base} (copy ${i})`)

  let lastErr: any = null
  for (const name of candidates) {
    try {
      const resp = await createFolder(parentId, name)
      return resp.id
    } catch (e: any) {
      lastErr = e
      if (!isNameConflictError(e)) throw e
    }
  }
  throw lastErr ?? new Error('create folder: name conflict')
}

async function runConcurrent<T>(tasks: Array<() => Promise<T>>, limit: number) {
  const n = Math.max(1, Math.min(limit, tasks.length))
  let next = 0
  const worker = async () => {
    while (true) {
      const idx = next++
      if (idx >= tasks.length) return
      await tasks[idx]()
    }
  }
  await Promise.all(Array.from({ length: n }, () => worker()))
}

async function copyFolderTree(sourceFolderId: number, sourceName: string, destParentId: number): Promise<number> {
  const newFolderId = await createFolderWithUniqueName(destParentId, sourceName)
  const src = await fetchChildren(sourceFolderId)

  const hc = (navigator as any)?.hardwareConcurrency
  const suggested = typeof hc === 'number' && hc > 0 ? Math.ceil(hc / 2) : 6
  const CONCURRENCY = Math.max(2, Math.min(8, suggested))

  const fileTasks = (src.files ?? []).map((fi) => () => copyFile(fi.id, newFolderId))
  await runConcurrent(fileTasks, CONCURRENCY)

  const folderTasks = (src.folders ?? []).map((sub) => () => copyFolderTree(sub.id, sub.name, newFolderId))
  await runConcurrent(folderTasks, Math.max(2, Math.min(4, CONCURRENCY)))

  return newFolderId
}

async function pasteToFolder(folderId: number) {
  if (!clipboard.value) return
  const { mode, fileIds, folderIds } = clipboard.value
  childrenError.value = null
  try {
    if (mode === 'copy') {
      const hc = (navigator as any)?.hardwareConcurrency
      const suggested = typeof hc === 'number' && hc > 0 ? Math.ceil(hc / 2) : 6
      const CONCURRENCY = Math.max(2, Math.min(8, suggested))

      const fileTasks = fileIds.map((fileId) => () => copyFile(fileId, folderId))
      await runConcurrent(fileTasks, CONCURRENCY)

      const folderTasks = folderIds.map((folderIdToCopy) => async () => {
        const meta = findVisibleChildFolderById(folderIdToCopy)
        const name = meta?.name ?? findFolderName(tree.value, folderIdToCopy) ?? `Folder #${folderIdToCopy}`
        await copyFolderTree(folderIdToCopy, name, folderId)
      })
      await runConcurrent(folderTasks, Math.max(2, Math.min(3, CONCURRENCY)))
    } else {
      const hc = (navigator as any)?.hardwareConcurrency
      const suggested = typeof hc === 'number' && hc > 0 ? Math.ceil(hc / 2) : 6
      const CONCURRENCY = Math.max(2, Math.min(8, suggested))

      const fileTasks = fileIds.map((fileId) => () => moveFile(fileId, folderId))
      await runConcurrent(fileTasks, CONCURRENCY)

      // Moving folders has more chances of constraints/tree effects; keep it sequential.
      for (const folderIdToMove of folderIds) {
        await moveFolder(folderIdToMove, folderId)
      }
    }
    clipboard.value = null
    clearItemSelection()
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
    if (isFileSelected(file.id)) {
      const next = new Set(selectedFileIds.value)
      next.delete(file.id)
      selectedFileIds.value = next
      recomputeSingleSelectionTargets()
    }
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

async function onDeleteSelection() {
  const { files, folders } = selectionCounts()
  if (files === 0 && folders === 0) return

  const parts: string[] = []
  if (folders) parts.push(`${folders} folder${folders === 1 ? '' : 's'}`)
  if (files) parts.push(`${files} file${files === 1 ? '' : 's'}`)
  const label = parts.join(' and ')

  const ok = await confirmDialog(
    'Delete',
    `Delete ${label}?
Folders will also delete all subfolders/files inside.`,
    { okText: 'Delete', danger: true }
  )
  if (!ok) return

  childrenError.value = null
  try {
    for (const fileId of Array.from(selectedFileIds.value)) {
      await deleteFile(fileId)
    }
    for (const folderId of Array.from(selectedChildFolderIds.value)) {
      await deleteFolder(folderId)
    }

    clearItemSelection()
    if (folders) await refreshTree()
    if (selectedId.value !== null) await selectFolder(selectedId.value)
  } catch (err: any) {
    childrenError.value = err?.message ?? String(err)
  }
}

function fileExt(name: string) {
  const i = name.lastIndexOf('.')
  return i >= 0 ? name.slice(i + 1).toLowerCase() : ''
}

function fileTypeLabel(name: string, mimeType?: string | null): string {
  const ext = fileExt(name)
  const mime = (mimeType ?? '').toLowerCase().trim()

  // Prefer extension for programming languages / formats.
  switch (ext) {
    case 'go':
      return 'Go'
    case 'ts':
      return 'TypeScript'
    case 'tsx':
      return 'TypeScript (TSX)'
    case 'js':
      return 'JavaScript'
    case 'jsx':
      return 'JavaScript (JSX)'
    case 'py':
      return 'Python'
    case 'java':
      return 'Java'
    case 'cs':
      return 'C#'
    case 'cpp':
      return 'C++'
    case 'c':
      return 'C'
    case 'rs':
      return 'Rust'
    case 'php':
      return 'PHP'
    case 'rb':
      return 'Ruby'
    case 'sql':
      return 'SQL'
    case 'json':
      return 'JSON'
    case 'yml':
    case 'yaml':
      return 'YAML'
    case 'xml':
      return 'XML'
    case 'toml':
      return 'TOML'
    case 'md':
      return 'Markdown'
    case 'txt':
    case 'log':
      return 'Text'
    case 'pdf':
      return 'PDF'
    case 'doc':
    case 'docx':
    case 'docm':
      return 'Word'
    case 'xls':
    case 'xlsx':
    case 'xlsm':
      return 'Excel'
    case 'csv':
    case 'tsv':
      return 'Spreadsheet'
    case 'ppt':
    case 'pptx':
    case 'pptm':
      return 'PowerPoint'
    case 'mp4':
    case 'mkv':
    case 'avi':
    case 'mov':
    case 'webm':
      return 'Video'
    case 'mp3':
    case 'wav':
    case 'flac':
    case 'aac':
    case 'm4a':
    case 'ogg':
      return 'Audio'
    case 'png':
    case 'jpg':
    case 'jpeg':
    case 'gif':
    case 'webp':
    case 'bmp':
    case 'svg':
      return 'Image'
  }

  // MIME fallback.
  if (mime.startsWith('image/')) return 'Image'
  if (mime.startsWith('video/')) return 'Video'
  if (mime.startsWith('audio/')) return 'Audio'
  if (mime.includes('pdf')) return 'PDF'
  if (mime.includes('officedocument.wordprocessingml') || mime.includes('msword')) return 'Word'
  if (mime.includes('officedocument.spreadsheetml') || mime.includes('ms-excel') || mime.includes('spreadsheet')) return 'Excel'
  if (mime.includes('officedocument.presentationml') || mime.includes('ms-powerpoint') || mime.includes('presentation')) return 'PowerPoint'
  if (mime.includes('json')) return 'JSON'
  if (mime.startsWith('text/')) return 'Text'

  return mimeType?.trim() ? mimeType.trim() : 'File'
}

function formatBytes(sizeBytes: number): string {
  if (!Number.isFinite(sizeBytes) || sizeBytes < 0) return ''
  if (sizeBytes < 1024) return `${Math.round(sizeBytes)} B`
  const units = ['KB', 'MB', 'GB', 'TB'] as const
  let v = sizeBytes / 1024
  let u = 0
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024
    u++
  }
  const digits = v < 10 ? 1 : 0
  return `${v.toFixed(digits)} ${units[u]}`
}

function formatDateLong(iso?: string | null): string {
  if (!iso) return ''
  // Backend uses Postgres to_char(..., '...OF') which may yield timezone like:
  // +07, +0700, or +07:00 depending on Postgres/version/format.
  // Normalize to ISO offset (+HH:MM) for reliable JS Date parsing.
  const trimmed = iso.trim()
  const normalized = trimmed
    .replace(/([+-]\d{2}):?(\d{2})$/, '$1:$2') // +0700 or +07:00 -> +07:00
    .replace(/([+-]\d{2})$/, '$1:00') // +07 -> +07:00
  const d = new Date(normalized)
  if (Number.isNaN(d.getTime())) return ''
  try {
    return d.toLocaleDateString(undefined, { year: 'numeric', month: 'long', day: 'numeric' })
  } catch {
    return d.toISOString().slice(0, 10)
  }
}

function folderItemsLabel(itemsCount?: number | null): string {
  if (itemsCount === null || itemsCount === undefined) return ''
  const n = Math.max(0, Math.trunc(itemsCount))
  return `${n} item${n === 1 ? '' : 's'}`
}

function sharingLabel(shared?: boolean | null): string {
  return shared ? 'Shared' : 'Private'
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
const visibleSharedFiles = computed(() => (sharedFiles.value ?? []).filter((f) => matchesFileTypeFilter(f)))

function selectFile(file: FileItem) {
  selectedFileIds.value = new Set([file.id])
  selectedChildFolderIds.value = new Set()
  recomputeSingleSelectionTargets()
}

watch(
  () => [authUser.value?.id ?? null, showDetailsPane.value, selectedId.value, selectedFile.value?.id ?? null] as const,
  () => {
    startSideDataPolling()
  }
)

watch(
  () => [authUser.value?.id ?? null, driveScope.value, selectedId.value, searchResults.value ? 1 : 0] as const,
  () => {
    loadViewPrefsForCurrentContext()
  }
)

watch(
  () => [viewMode.value, fileTypeFilter.value, showDetailsPane.value, showPreviewPane.value] as const,
  () => {
    persistViewPrefsForCurrentContext()
  }
)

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

async function onRestoreTrashFolder(item: TrashFolderItem) {
  trashError.value = null
  try {
    await restoreFolder(item.id)
    await refreshTrash()
    // Keep trees in sync for when user switches views.
    void refreshTree()
  } catch (e: any) {
    const msg = e?.message ?? String(e)
    if (isNameConflictError(e)) {
      const ok = await confirmDialog(
        'Restore folder',
        `Folder "${item.name}" already exists in the destination.
Restore as copy instead?`,
        { okText: 'Restore as copy' }
      )
      if (!ok) return
      try {
        await restoreFolderWithConflict(item.id, 'keep_both')
        await refreshTrash()
        void refreshTree()
        return
      } catch (e2: any) {
        trashError.value = e2?.message ?? String(e2)
        return
      }
    }
    trashError.value = msg
  }
}

async function onDeleteTrashFolderPermanent(item: TrashFolderItem) {
  const ok = await confirmDialog(
    'Delete forever',
    `Permanently delete folder "${item.name}"? This cannot be undone.`,
    { okText: 'Delete forever', danger: true }
  )
  if (!ok) return
  trashError.value = null
  try {
    await deleteFolderPermanent(item.id)
    await refreshTrash()
    void refreshTree()
  } catch (e: any) {
    trashError.value = e?.message ?? String(e)
  }
}

async function onRestoreTrashFile(item: TrashFileItem) {
  trashError.value = null
  try {
    await restoreFile(item.id)
    await refreshTrash()
    void refreshTree()
  } catch (e: any) {
    const msg = e?.message ?? String(e)
    if (isNameConflictError(e)) {
      const ok = await confirmDialog(
        'Restore file',
        `File "${item.name}" already exists in the destination.
Restore as copy instead?`,
        { okText: 'Restore as copy' }
      )
      if (!ok) return
      try {
        await restoreFileWithConflict(item.id, 'keep_both')
        await refreshTrash()
        void refreshTree()
        return
      } catch (e2: any) {
        trashError.value = e2?.message ?? String(e2)
        return
      }
    }
    trashError.value = msg
  }
}

async function onDeleteTrashFilePermanent(item: TrashFileItem) {
  const ok = await confirmDialog(
    'Delete forever',
    `Permanently delete file "${item.name}"? This cannot be undone.`,
    { okText: 'Delete forever', danger: true }
  )
  if (!ok) return
  trashError.value = null
  try {
    await deleteFilePermanent(item.id)
    await refreshTrash()
    void refreshTree()
  } catch (e: any) {
    trashError.value = e?.message ?? String(e)
  }
}

async function onCreateFolder() {
  await onCreateFolderAt(selectedId.value)
}

async function onCreateFolderAt(parentId: number | null) {
  const next = await promptDialog('New folder', '', { okText: 'Create', placeholder: 'Folder name' })
  if (!next || !next.trim()) return
  childrenError.value = null
  try {
    const created = await createFolder(parentId, next.trim())
    await refreshTree()
    if (parentId !== null && selectedId.value === parentId) await selectFolder(parentId)
    if (parentId === null) await selectFolder(created.id)
  } catch (err: any) {
    const msg = (err?.message ?? String(err)) as string
    if (/\(folder name already exists\)/i.test(msg) || /uq_folders_child_name/i.test(msg) || /SQLSTATE\s*23505/i.test(msg)) {
      childrenError.value = 'Folder name already exists in this location.'
    } else {
      childrenError.value = msg
    }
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
  resetOfficeViewerState()
  resetViewerTextState()
  if (viewerObjectUrl.value) {
    URL.revokeObjectURL(viewerObjectUrl.value)
    viewerObjectUrl.value = null
  }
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
    const { blob } = await downloadFileBlob(file.id)
    const url = URL.createObjectURL(blob)
    viewerObjectUrl.value = url
    viewerDataUrl.value = url
    return
  }

  // Office: best fidelity is server-side PDF conversion; PPTX can also be rendered client-side.
  if (isOffice) {
    // All Office previews are handled client-side.
    await loadOfficePreview(file, ext)
    return
  }

  // Text/code/json: show inline preview.
  if (isTextLike(viewerMime.value, ext)) {
    try {
      await loadTextPreview(file, ext)
      return
    } catch (e: any) {
      // Fall back to generic path below.
      viewerTextNotice.value = e?.message ?? String(e)
    }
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

watch([viewerIsText, viewerText, viewerCodeColorMode], () => {
  // Recompute highlighting when toggling mode or changing content.
  const lower = viewerTitle.value.toLowerCase()
  const ext = lower.includes('.') ? lower.split('.').pop() ?? '' : ''
  void updateHighlighted(ext)
})

function closeViewer() {
  viewerOpen.value = false
  viewerTitle.value = ''
  viewerMime.value = ''
  viewerDataUrl.value = null
  viewerFileId.value = null
  resetOfficeViewerState()
  resetViewerTextState()
  if (viewerObjectUrl.value) {
    URL.revokeObjectURL(viewerObjectUrl.value)
    viewerObjectUrl.value = null
  }
  if (selectedId.value !== null && tree.value.length) replaceUrlQuery({ folderId: selectedId.value, fileName: null })
}

async function onDownloadViewer() {
  if (viewerFileId.value === null) return
  const { blob, filename } = await downloadFileBlob(viewerFileId.value)
  const url = URL.createObjectURL(blob)
  try {
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    a.rel = 'noopener'
    document.body.appendChild(a)
    a.click()
    a.remove()
  } finally {
    URL.revokeObjectURL(url)
  }
}

function openUrl(url: string) {
  const w = window.open(url, '_blank', 'noopener,noreferrer')
  if (!w) window.location.href = url
}

function onFileRowClick(file: FileItem) {
  // (kept for backward-compat callsites; prefer onFileRowClickWithEvent)
  selectedFileIds.value = new Set([file.id])
  selectedChildFolderIds.value = new Set()
  recomputeSingleSelectionTargets()
}

function onFileRowClickWithEvent(e: MouseEvent, file: FileItem) {
  const toggle = e.ctrlKey || e.metaKey
  if (!toggle) {
    selectedFileIds.value = new Set([file.id])
    selectedChildFolderIds.value = new Set()
  } else {
    const next = new Set(selectedFileIds.value)
    if (next.has(file.id)) next.delete(file.id)
    else next.add(file.id)
    selectedFileIds.value = next
    // keep folder selections when toggling
  }
  recomputeSingleSelectionTargets()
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
  loadAuthToken()
  loadNotifLastSeen()
  loadCodeColorModeFallback()
  await refreshMe()

  const saved = (() => {
    try {
      return localStorage.getItem('theme')
    } catch {
      return null
    }
  })()
  if (saved === 'light' || saved === 'night') applyTheme(saved)
  else applyTheme(window.matchMedia?.('(prefers-color-scheme: light)')?.matches ? 'light' : 'night')

  if (authUser.value) {
    await refreshTree()
    await applyUrlSelectionFromQuery()

    await refreshNotifications()
    if (!notifTimer) {
      notifTimer = window.setInterval(() => void refreshNotifications(), 15000)
    }
  }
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
  // Terminal toggle should work even when focus is inside an input.
  if (e.ctrlKey && (e.code === 'Backquote' || e.key === '`')) {
    e.preventDefault()
    toggleTerminal()
    return
  }

  if (isEditableTarget(e.target)) return

  // Explorer-like navigation
  if (e.altKey && !e.ctrlKey && !e.metaKey) {
    if (e.key === 'ArrowLeft') {
      e.preventDefault()
      void goBack()
      return
    }
    if (e.key === 'ArrowRight') {
      e.preventDefault()
      void goForward()
      return
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault()
      void goUp()
      return
    }
  }

  if (e.ctrlKey && (e.key === 'f' || e.key === 'F')) {
    e.preventDefault()
    searchInputEl.value?.focus()
  }
  if (e.ctrlKey && (e.key === 'l' || e.key === 'L')) {
    e.preventDefault()
    beginEditAddress()
  }
  if (e.ctrlKey && (e.code === 'Backquote' || e.key === '`')) {
    e.preventDefault()
    toggleTerminal()
  }
  if (e.ctrlKey && (e.key === 'a' || e.key === 'A')) {
    e.preventDefault()
    selectAllVisibleItems()
  }
  if (e.ctrlKey && (e.key === 'c' || e.key === 'C')) {
    e.preventDefault()
    onCopySelection()
  }
  if (e.ctrlKey && (e.key === 'x' || e.key === 'X')) {
    e.preventDefault()
    onCutSelection()
  }
  if (e.ctrlKey && (e.key === 'v' || e.key === 'V')) {
    if (clipboard.value) {
      e.preventDefault()
      void onPaste()
    }
  }
  if (e.key === 'Delete') {
    const { files, folders } = selectionCounts()
    if (files || folders) {
      e.preventDefault()
      void onDeleteSelection()
    }
  }
  if (e.key === 'Escape') {
    closeMenu()
    const { files, folders } = selectionCounts()
    if (files || folders) clearItemSelection()
  }
}

function findTreeNodeById(id: number): FolderNode | null {
  const walk = (nodes: FolderNode[]): FolderNode | null => {
    for (const n of nodes) {
      if (n.id === id) return n
      const hit = walk(n.children ?? [])
      if (hit) return hit
    }
    return null
  }
  return walk(tree.value)
}

async function refreshCurrentFolderChildren() {
  if (selectedId.value === null) return
  loadingChildren.value = true
  childrenError.value = null
  try {
    children.value = await fetchChildren(selectedId.value)
  } catch (e: any) {
    childrenError.value = e?.message ?? String(e)
  } finally {
    loadingChildren.value = false
  }
}

const folderColorPalette = [
  '#BCAAA4', '#E57373', '#F44336', '#FF7043', '#FF9800', '#FFB74D', '#FFEE58',
  '#FFD54F', '#4FC3F7', '#64B5F6', '#90CAF9', '#A5D6A7', '#81C784', '#4DB6AC',
  '#26A69A', '#66BB6A', '#9CCC65', '#DCE775', '#B0BEC5', '#BDBDBD', '#CE93D8',
  '#F48FB1', '#BA68C8', '#9575CD', '#7986CB', '#8C9EFF', '#B388FF'
] as const

async function setFolderColorAndRefresh(folderId: number, color: string | null) {
  try {
    await setFolderColor(folderId, color)
    await refreshTree()
    await refreshCurrentFolderChildren()
  } catch (e: any) {
    childrenError.value = e?.message ?? String(e)
  }
}

onMounted(() => {
  window.addEventListener('keydown', onGlobalKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKeydown)
  if (searchTimer) window.clearTimeout(searchTimer)
  if (notifTimer) window.clearInterval(notifTimer)
  stopSideDataPolling()
})

function buildFolderMenuItems(folder: { id: number; name?: string; color?: string | null }): ContextMenuItem[] {
  const folderLabel = folder.name ?? `Folder #${folder.id}`
  const selectionIncludesFolder = isChildFolderSelected(folder.id)
  const counts = selectionIncludesFolder ? selectionCounts() : { files: 0, folders: 1 }

  const ensureTargetFolderSelected = () => {
    if (selectionIncludesFolder) return
    selectedChildFolderIds.value = new Set([folder.id])
    selectedFileIds.value = new Set()
    recomputeSingleSelectionTargets()
  }

  const selectionLabel = (() => {
    const parts: string[] = []
    if (counts.folders) parts.push(`${counts.folders} folder${counts.folders === 1 ? '' : 's'}`)
    if (counts.files) parts.push(`${counts.files} file${counts.files === 1 ? '' : 's'}`)
    return parts.join(' and ')
  })()
  const canRenameSingleFolder = counts.folders === 1 && counts.files === 0
  const canShareSingleFolder = canRenameSingleFolder
  const canColorSingleFolder = canRenameSingleFolder
  const shouldZipDownload = counts.files + counts.folders > 1

  const items: ContextMenuItem[] = [
    {
      label: 'Open',
      onClick: () => selectFolder(folder.id)
    },
    {
      label: shouldZipDownload ? `Download (${selectionLabel})` : 'Download',
      onClick: () => {
        if (shouldZipDownload) onDownloadSelectionZip()
        else void downloadFolderAsZip(folder.id, folderLabel)
      }
    },
    { type: 'separator' },
    {
      label: `Cut${selectionLabel ? ` (${selectionLabel})` : ''}`,
      shortcut: 'Ctrl+X',
      onClick: () => {
        ensureTargetFolderSelected()
        onCutSelection()
      }
    },
    {
      label: `Copy${selectionLabel ? ` (${selectionLabel})` : ''}`,
      shortcut: 'Ctrl+C',
      onClick: () => {
        ensureTargetFolderSelected()
        onCopySelection()
      }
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
      disabled: !canRenameSingleFolder,
      onClick: () => onRenameFolderAction(folder.id, folder.name)
    },
    { type: 'separator' },
    {
      type: 'color-palette',
      label: 'Folder color',
      colors: [...folderColorPalette],
      value: (folder.color ?? null) as any,
      allowClear: true,
      onPick: (c: string | null) => (canColorSingleFolder ? setFolderColorAndRefresh(folder.id, c) : undefined)
    } as any,
    {
      label: 'Delete',
      danger: true,
      shortcut: 'Del',
      onClick: () => (counts.files + counts.folders > 1 ? onDeleteSelection() : onDeleteFolderAction(folder.id, folder.name))
    }
    ,
    { type: 'separator' },
    {
      label: 'Share…',
      disabled: !canShareSingleFolder,
      onClick: () => openShareForFolder(folder.id, folderLabel)
    }
  ]

  return items
}

function openFolderMenuFromPayload(payload: { id: number; name: string; x: number; y: number }) {
  void selectFolder(payload.id)
  const node = findTreeNodeById(payload.id)
  openMenuAt(payload.x, payload.y, buildFolderMenuItems({ id: payload.id, name: payload.name, color: node?.color ?? null }))
}

function openFolderMenuFromEvent(e: MouseEvent, folder: { id: number; name?: string; color?: string | null }) {
  // Right-click on a child folder should NOT navigate into it.
  // Only select it as a target for actions (Share/Rename/Delete/etc).
  if (!isChildFolderSelected(folder.id)) {
    selectedChildFolderIds.value = new Set([folder.id])
    selectedFileIds.value = new Set()
    recomputeSingleSelectionTargets()
  }
  openMenuAt(e.clientX, e.clientY, buildFolderMenuItems(folder))
}

function openFileContextMenu(e: MouseEvent, file: FileItem) {
  if (!isFileSelected(file.id)) {
    selectedFileIds.value = new Set([file.id])
    selectedChildFolderIds.value = new Set()
    recomputeSingleSelectionTargets()
  }

  const counts = selectionCounts()
  const selectionLabel = (() => {
    const parts: string[] = []
    if (counts.folders) parts.push(`${counts.folders} folder${counts.folders === 1 ? '' : 's'}`)
    if (counts.files) parts.push(`${counts.files} file${counts.files === 1 ? '' : 's'}`)
    return parts.join(' and ')
  })()
  const canRenameSingleFile = counts.files === 1 && counts.folders === 0
  const canShareSingleFile = canRenameSingleFile
  const shouldZipDownload = counts.files + counts.folders > 1 || counts.folders > 0

  const items: ContextMenuItem[] = [
    {
      label: 'View',
      onClick: () => onView(file)
    },
    {
      label: shouldZipDownload ? `Download (${selectionLabel})` : 'Download',
      onClick: () => (shouldZipDownload ? onDownloadSelectionZip() : onDownloadAuthed(file))
    },
    { type: 'separator' },
    {
      label: `Cut${selectionLabel ? ` (${selectionLabel})` : ''}`,
      shortcut: 'Ctrl+X',
      onClick: () => onCutSelection()
    },
    {
      label: `Copy${selectionLabel ? ` (${selectionLabel})` : ''}`,
      shortcut: 'Ctrl+C',
      onClick: () => onCopySelection()
    },
    { type: 'separator' },
    {
      label: 'Rename',
      shortcut: 'F2',
      disabled: !canRenameSingleFile,
      onClick: () => onRename(file)
    },
    {
      label: 'Delete',
      danger: true,
      shortcut: 'Del',
      onClick: () => (counts.files + counts.folders > 1 ? onDeleteSelection() : onDeleteFile(file))
    }
    ,
    { type: 'separator' },
    {
      label: 'Share…',
      disabled: !canShareSingleFile,
      onClick: () => openShareForFile(file)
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
  <div class="app" :class="{ hasTerminal: terminalOpen }">
    <LoginDialog :open="loginOpen" @close="loginOpen = false" @logged-in="refreshMe().then(() => onRefreshClick())" />

    <NotificationsDialog :open="notificationsOpen" :items="notifications" @close="notificationsOpen = false"
      @mark-read="markNotificationsRead" @open="onOpenNotification" />

    <ShareDialog v-if="shareTarget" :open="shareOpen" :resource-type="shareTarget.type" :resource-id="shareTarget.id"
      :title="shareTarget.title" @close="shareOpen = false" @changed="refreshSideData" />

    <Teleport to="body">
      <div v-if="uploadProgressOpen" class="upRoot" @contextmenu.prevent>
        <div class="upPanel" role="status" aria-live="polite">
          <div class="upHeader">
            <strong>Progress</strong>
            <button class="upX" type="button" :disabled="uploadBusy" title="Close" @click="closeUploadProgress">
              ✕
            </button>
          </div>

          <div class="upSummary">
            <div class="upLine1">{{ uploadProgressSummary }}</div>
            <div class="muted upLine2">
              <template v-if="uploadBusy && uploadProgressTotalBytes">
                {{ formatBytes(uploadProgressUploadedBytes) }} / {{ formatBytes(uploadProgressTotalBytes) }} ({{ uploadProgressPercent }}%)
              </template>
              <template v-else>
                {{ formatBytes(uploadProgressTotalBytes) }}
              </template>
            </div>
          </div>

          <div class="upList">
            <div v-for="(it, idx) in uploadProgressItems" :key="`${idx}-${it.relPath}`" class="upItem">
              <div class="upItemRow">
                <span class="upDot" :class="`s-${it.status}`" />
                <span class="upName" :title="it.relPath">{{ it.name }}</span>
                <span class="muted upSize">{{ formatBytes(it.sizeBytes) }}</span>
                <button
                  v-if="!uploadBusy && (it.status === 'error' || it.status === 'cancelled') && it.file && typeof it.targetFolderId === 'number'"
                  class="upRetry"
                  type="button"
                  title="Retry"
                  @click="retryUploadItem(idx)"
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path
                      d="M12 6a6 6 0 1 1-5.657 4H4.5a.75.75 0 0 1-.53-1.28l2.5-2.5a.75.75 0 0 1 1.06 0l2.5 2.5A.75.75 0 0 1 9.5 10H7.93A4.5 4.5 0 1 0 12 7.5c-.63 0-1.24.13-1.8.37a.75.75 0 0 1-.6-1.37A6 6 0 0 1 12 6Z"
                    />
                  </svg>
                </button>
              </div>
              <div v-if="it.relPath && it.relPath !== it.name" class="muted upPath">{{ it.relPath }}</div>
              <div v-if="it.status === 'uploading' && typeof it.uploadedBytes === 'number' && it.sizeBytes" class="upProg">
                <div class="upBar" role="progressbar" :aria-valuenow="Math.floor((it.uploadedBytes / it.sizeBytes) * 100)" aria-valuemin="0" aria-valuemax="100">
                  <div class="upBarFill" :style="{ width: `${Math.max(0, Math.min(100, Math.floor((it.uploadedBytes / it.sizeBytes) * 100)))}%` }" />
                </div>
                <div class="muted upProgText">
                  {{ formatBytes(it.uploadedBytes) }} / {{ formatBytes(it.sizeBytes) }} ({{ Math.floor((it.uploadedBytes / it.sizeBytes) * 100) }}%)
                </div>
              </div>
              <div v-if="it.error" class="muted upErr">{{ it.error }}</div>
            </div>
          </div>

          <div class="upFooter">
            <span v-if="uploadProgressFooterText" class="muted" style="font-size: 12px">{{ uploadProgressFooterText }}</span>
            <div style="flex: 1" />
            <button v-if="uploadBusy" type="button" class="danger" @click="cancelUpload">Cancel</button>
            <button
              v-else-if="uploadProgressRetryableCount"
              type="button"
              class="upFooterBtn"
              title="Retry all failed uploads"
              @click="retryAllFailedUploads"
            >
              <span class="upFooterBtnIcon" aria-hidden="true">
                <svg viewBox="0 0 24 24">
                  <path
                    d="M12 6a6 6 0 1 1-5.657 4H4.5a.75.75 0 0 1-.53-1.28l2.5-2.5a.75.75 0 0 1 1.06 0l2.5 2.5A.75.75 0 0 1 9.5 10H7.93A4.5 4.5 0 1 0 12 7.5c-.63 0-1.24.13-1.8.37a.75.75 0 0 1-.6-1.37A6 6 0 0 1 12 6Z"
                  />
                </svg>
              </span>
              Retry failed ({{ uploadProgressRetryableCount }})
            </button>
            <button v-else type="button" @click="closeUploadProgress">Close</button>
          </div>
        </div>
      </div>
    </Teleport>

    <div class="topbar">
      <div class="commandBar">
        <div class="chromeRow chromeRow1">
          <div class="cmdGroup">
            <button class="cmdBtn" type="button" :disabled="!canGoBack" @click="goBack" title="Back (Alt+←)">
              Back
            </button>
            <button class="cmdBtn" type="button" :disabled="!canGoForward" @click="goForward" title="Forward (Alt+→)">
              Forward
            </button>
            <button class="cmdBtn" type="button" :disabled="!canGoUp" @click="goUp" title="Up (Alt+↑)">
              Up
            </button>
          </div>

          <div class="chromeCenter">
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
          </div>

          <div class="searchWrap">
            <input ref="searchInputEl" class="searchInput" v-model="searchQuery"
              placeholder="Search Home (Ctrl+F) — try: movie/horror" />
            <span v-if="searchLoading" class="muted" style="font-size: 12px">Searching…</span>
          </div>
        </div>

        <div class="chromeRow chromeRow2 chromeRibbon">
          <div class="cmdGroup">
            <button class="cmdBtn" :disabled="selectedId === null || driveScope === 'trash'" @click="onCreateFolder"
              title="New folder">
              New
            </button>
            <button class="cmdBtn" :disabled="driveScope === 'trash' || !clipboard || selectedId === null"
              @click="onPaste" title="Paste">
              Paste
            </button>
            <button class="cmdBtn" @click="onRefreshClick" title="Refresh">
              Refresh
            </button>
          </div>

          <div class="cmdDivider" />

          <div class="cmdGroup">
            <button class="cmdBtn" type="button" @click="openViewMenu">View</button>
            <button class="cmdBtn" type="button" @click="openFilterMenu">Filter</button>
            <button class="cmdBtn" type="button" @click="toggleTerminal" title="Terminal (Ctrl+`)">Terminal</button>
            <button class="cmdBtn" type="button" @click="toggleTheme"
              :title="themeMode === 'night' ? 'Switch to Light' : 'Switch to Night'">
              Theme: {{ themeMode === 'night' ? 'Night' : 'Light' }}
            </button>
          </div>

          <div style="flex: 1" />

          <div class="cmdGroup" style="gap: 10px">
            <span class="muted" style="font-size: 12px" v-if="authUser">Signed in: {{ authUser.displayName }}</span>
            <button v-if="authUser" class="cmdBtn" type="button"
              @click="notificationsOpen = true; void refreshNotifications()">
              Notifications<span v-if="unreadCount" class="badge">{{ unreadCount }}</span>
            </button>
            <button v-if="!authUser" class="cmdBtn" type="button" @click="loginOpen = true">Login</button>
            <button v-else class="cmdBtn" type="button" @click="onLogout">Logout</button>
          </div>
        </div>
      </div>
    </div>

    <div class="shell" :class="{ hasPane: showDetailsPane || showPreviewPane }">
      <div class="panel left">
        <div class="panelTitle">Drive</div>
        <div class="driveNav">
          <button class="navBtn" type="button" :class="{ active: driveScope === 'all' }"
            @click="setDriveScope('all')">Home</button>
          <button class="navBtn" type="button" :class="{ active: driveScope === 'owned' }"
            @click="setDriveScope('owned')">My Drive</button>
          <button class="navBtn" type="button" :class="{ active: driveScope === 'shared' }"
            @click="setDriveScope('shared')">Shared with me</button>
          <button class="navBtn" type="button" :class="{ active: driveScope === 'trash' }"
            @click="setDriveScope('trash')">Trash</button>
        </div>

        <template v-if="driveScope !== 'trash'">
          <div class="panelTitle panelTitleRow" style="margin-top: 10px">
            <span>Folders</span>
            <button v-if="driveScope !== 'shared'" class="panelTitleBtn" type="button" @click="onCreateFolderAt(null)" title="New root folder">
              + Folder
            </button>
          </div>

          <template v-if="driveScope === 'shared' && sharedView === 'files'">
            <div class="list muted">Folders are hidden in Files view.</div>
          </template>
          <template v-else>
            <input class="input" v-model="filterText" placeholder="Search folders (optional)…" />

            <div v-if="loadingTree" class="list muted">Loading tree…</div>
            <div v-else-if="treeError" class="list">Error: {{ treeError }}</div>
            <div v-else class="list" :class="{ dropTarget: dragActive && dragOverFolderId === 0 }"
              @dragover.prevent @dragenter.prevent="onDragEnterRoot" @drop="onDropToRoot">
              <FolderTree :nodes="tree" :open-ids="openIds" :selected-id="selectedId" :filter-text="filterText"
                :current-user-id="authUser?.id ?? null"
                :drag-active="dragActive" :drag-over-folder-id="dragOverFolderId"
                @toggle="toggleOpen" @select="selectFolder" @context="openFolderMenuFromPayload"
                @dragenter="(p: any) => onDragEnterFolder(p.id)"
                @dragstart="(p: any) => setDragDataForPayload(p.ev as any, { fileIds: [], folderIds: [p.id] })"
                @dragend="onDragEndAny"
                @drop="(p: any) => { const payload = parseDragPayload(p.ev as any); if (payload) movePayloadToFolder(p.id, payload) }" />
            </div>
          </template>
        </template>

        <template v-else>
          <div class="list muted">Trash items are shown on the right.</div>
        </template>
      </div>

      <div class="panel" @contextmenu.prevent="openContentBlankMenu">
        <div class="panelTitle panelTitleRow">
          <span>{{ driveScope === 'trash' ? 'Trash' : 'Contents' }}</span>
          <div v-if="driveScope === 'shared'" class="segmented" @click.stop>
            <button class="segBtn" type="button" :class="{ active: sharedView === 'folders' }" @click="sharedView = 'folders'">Folders</button>
            <button class="segBtn" type="button" :class="{ active: sharedView === 'files' }" @click="sharedView = 'files'">Files</button>
            <button class="segBtn" type="button" :class="{ active: sharedView === 'both' }" @click="sharedView = 'both'">Both</button>
          </div>
          <div style="display: inline-flex; align-items: center; gap: 8px">
            <button class="panelTitleBtn" type="button"
              :disabled="driveScope === 'trash' || selectedId === null || folderZipBusy" @click="onShareCurrentFolder">
              Share
            </button>
            <button class="panelTitleBtn" type="button" :disabled="selectedId === null || folderZipBusy"
              @click="onCopyFolderLink">
              Copy link
            </button>
            <button class="panelTitleBtn" type="button"
              :disabled="driveScope === 'trash' || folderZipBusy || (selectedFileIds.size + selectedChildFolderIds.size) === 0"
              @click="onDownloadSelectionZip" title="Download selected items as ZIP">
              Download selected
            </button>
            <button class="panelTitleBtn" type="button" :disabled="selectedId === null || folderZipBusy"
              @click="onDownloadCurrentFolder">
              Download
            </button>
            <span v-if="copyLinkNotice" class="muted" style="font-size: 12px">{{ copyLinkNotice }}</span>
            <span v-if="folderZipStatus" class="muted" style="font-size: 12px">{{ folderZipStatus }}</span>
          </div>
        </div>

        <template v-if="driveScope === 'trash'">
          <div v-if="trashLoading" class="list muted">Loading trash…</div>
          <div v-else-if="trashError" class="list">Error: {{ trashError }}</div>
          <div v-else-if="!trash" class="list muted">(empty)</div>
          <div v-else class="card" @click.self="closeMenu(); clearItemSelection()">
            <div class="muted" style="margin-bottom: 8px">
              Items in Trash can be restored or deleted forever.
            </div>

            <div class="hr" />
            <div><strong>Folders</strong> <span class="muted">({{ trash.folders.length }})</span></div>
            <div v-if="trash.folders.length === 0" class="muted">(none)</div>
            <div v-else class="detailsTable" style="margin-top: 6px">
              <div class="detailsHeader" style="grid-template-columns: 1fr 160px 220px">
                <div>Name</div>
                <div>Deleted</div>
                <div>Actions</div>
              </div>
              <div v-for="f in trash.folders" :key="`f-${f.id}`" class="detailsRow"
                style="grid-template-columns: 1fr 160px 220px">
                <div class="detailsName">
                  <span class="icon"><FolderIcon :size="18" :color="(f as any).color ?? null" /></span>
                  <span>{{ f.name }}</span>
                  <span class="muted">#{{ f.id }}</span>
                </div>
                <div class="muted">{{ f.deletedAt }}</div>
                <div class="row" style="gap: 8px; justify-content: flex-end">
                  <button type="button" @click="onRestoreTrashFolder(f)">Restore</button>
                  <button type="button" class="danger" @click="onDeleteTrashFolderPermanent(f)">Delete forever</button>
                </div>
              </div>
            </div>

            <div class="hr" />
            <div><strong>Files</strong> <span class="muted">({{ trash.files.length }})</span></div>
            <div v-if="trash.files.length === 0" class="muted">(none)</div>
            <div v-else class="detailsTable" style="margin-top: 6px">
              <div class="detailsHeader" style="grid-template-columns: 1fr 110px 160px 220px">
                <div>Name</div>
                <div style="text-align: right">Size</div>
                <div>Deleted</div>
                <div>Actions</div>
              </div>
              <div v-for="fi in trash.files" :key="`fi-${fi.id}`" class="detailsRow"
                style="grid-template-columns: 1fr 110px 160px 220px">
                <div class="detailsName">
                  <span class="icon">
                    <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                  </span>
                  <span>{{ fi.name }}</span>
                  <span class="muted">#{{ fi.id }}</span>
                </div>
                <div class="muted" style="text-align: right">{{ formatBytes(fi.sizeBytes) }}</div>
                <div class="muted">{{ fi.deletedAt }}</div>
                <div class="row" style="gap: 8px; justify-content: flex-end">
                  <button type="button" @click="onRestoreTrashFile(fi)">Restore</button>
                  <button type="button" class="danger" @click="onDeleteTrashFilePermanent(fi)">Delete forever</button>
                </div>
              </div>
            </div>
          </div>
        </template>

        <template v-else>
          <template v-if="driveScope === 'shared' && sharedView !== 'folders'">
            <div class="card" style="margin-bottom: 10px" @click.self="closeMenu(); clearItemSelection()">
              <div class="row" style="gap: 10px; cursor: default; padding: 0; margin-bottom: 8px">
                <div style="padding: 6px 0"><strong>Files shared with me</strong></div>
                <div style="flex: 1"></div>
                <button class="panelTitleBtn" type="button" :disabled="sharedFilesLoading" @click="refreshSharedFiles">
                  Refresh
                </button>
              </div>
              <div class="hr" />

              <div v-if="sharedFilesLoading" class="muted">Loading shared files…</div>
              <div v-else-if="sharedFilesError" class="list">Error: {{ sharedFilesError }}</div>
              <div v-else-if="!sharedFiles || sharedFiles.length === 0" class="muted">(no shared files)</div>
              <div v-else-if="visibleSharedFiles.length === 0" class="muted">(no files match this filter)</div>

              <template v-else-if="viewMode === 'tiles'">
                <div class="fileGrid" style="padding: 8px 0">
                  <div v-for="fi in visibleSharedFiles" :key="`sf-${fi.id}`" class="tile"
                    :class="{ selected: selectedFile?.id === fi.id }"
                    @click="selectSharedFile(fi as any)" @dblclick="onView(fi as any)">
                    <div class="tileIcon">
                      <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="28" />
                    </div>
                    <div class="tileName">{{ fi.name }}</div>
                    <div class="tileMeta muted">{{ formatBytes(fi.sizeBytes) }}</div>
                  </div>
                </div>
              </template>

              <template v-else-if="viewMode === 'details'">
                <div class="detailsTable" style="margin-top: 6px">
                  <div class="detailsHeader" style="grid-template-columns: 1fr 170px 120px">
                    <div>Name</div>
                    <div>Modified</div>
                    <div style="text-align: right">Size</div>
                  </div>
                  <div v-for="fi in visibleSharedFiles" :key="`sf-${fi.id}`" class="detailsRow"
                    style="grid-template-columns: 1fr 170px 120px"
                    :class="{ selected: selectedFile?.id === fi.id }"
                    @click="selectSharedFile(fi as any)" @dblclick="onView(fi as any)">
                    <div class="detailsName" :title="`${fileTypeLabel(fi.name, fi.mimeType)}${fi.mimeType ? ' • ' + fi.mimeType : ''}`">
                      <span class="icon">
                        <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                      </span>
                      <button class="nameBtn" type="button" @click.stop="selectSharedFile(fi as any); onView(fi as any)">
                        {{ fi.name }}
                      </button>
                      <span class="muted">#{{ fi.id }}</span>
                    </div>
                    <div class="muted">{{ formatDateLong((fi as any).updatedAt) }}</div>
                    <div class="muted" style="text-align: right">{{ formatBytes(fi.sizeBytes) }}</div>
                  </div>
                </div>
              </template>

              <template v-else>
                <div v-for="fi in visibleSharedFiles" :key="`sf-${fi.id}`" class="row" style="gap: 10px"
                  :class="{ selected: selectedFile?.id === fi.id }"
                  @click="selectSharedFile(fi as any)" @dblclick="onView(fi as any)">
                  <span class="icon">
                    <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                  </span>
                  <button class="nameBtn" type="button" @click.stop="selectSharedFile(fi as any); onView(fi as any)">
                    {{ fi.name }}
                  </button>
                  <span class="muted">{{ formatBytes(fi.sizeBytes) }}</span>
                  <span class="muted" :title="fi.mimeType">{{ fileTypeLabel(fi.name, fi.mimeType) }}</span>
                </div>
              </template>
            </div>
          </template>

          <template v-if="driveScope !== 'shared' || sharedView !== 'files'">
          <div v-if="selectedId === null" class="card" @click.self="closeMenu(); clearItemSelection()">
            <template v-if="searchError">Search error: {{ searchError }}</template>
            <template v-else-if="searchResults">
              <div><strong>Search results</strong></div>
              <div class="muted">Folders ({{ searchResults.folders.length }})</div>
              <div v-for="f in searchResults.folders" :key="f.id" class="row" @click.left="selectFolder(f.id)"
                @dragover.prevent
                @dragenter.prevent="onDragEnterFolder(f.id)"
                @drop="onDropToFolder($event as any, f.id)"
                :class="{ dropTarget: dragActive && dragOverFolderId === f.id }">
                <span class="icon"><FolderIcon :size="18" :color="(f as any).color ?? null" /></span>
                <span>{{ f.name }}</span>
                <span class="muted">#{{ f.id }}</span>
              </div>

              <div class="hr" />
              <div class="muted">Files ({{ searchResults.files.length }})</div>
              <template v-if="viewMode === 'tiles'">
                <div class="fileGrid">
                  <div v-for="fi in visibleSearchFiles" :key="fi.id" class="tile"
                    :class="{ selected: isFileSelected((fi as any).id), cut: isFileCut((fi as any).id) }"
                    @click="onFileRowClickWithEvent($event, fi as any)"
                    draggable="true" @dragstart="onDragStartFile($event as any, fi as any)" @dragend="onDragEndAny"
                    @dblclick="onView(fi as any)" @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                    <div class="tileIcon">
                      <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="28" />
                    </div>
                    <div class="tileName">{{ fi.name }}</div>
                    <div class="tileMeta muted">{{ formatBytes(fi.sizeBytes) }}</div>
                  </div>
                </div>
              </template>
              <template v-else-if="viewMode === 'details'">
                <div class="detailsTable">
                  <div class="detailsHeader" style="grid-template-columns: 34px 1fr 170px 120px 120px">
                    <div class="selCell">
                      <input class="selBox" type="checkbox"
                        :checked="visibleSearchFiles.length > 0 && visibleSearchFiles.every((f: any) => isFileSelected((f as any).id))"
                        @click.stop
                        @change="(e: any) => { const checked = !!e?.target?.checked; for (const f of visibleSearchFiles as any) toggleFileSelection(f as any, checked) }" />
                    </div>
                    <div>Name</div>
                    <div>Modified</div>
                    <div style="text-align: right">File size</div>
                    <div>Sharing</div>
                  </div>
                  <div v-for="fi in visibleSearchFiles" :key="fi.id" class="detailsRow"
                    style="grid-template-columns: 34px 1fr 170px 120px 120px"
                    :class="{ selected: isFileSelected((fi as any).id), cut: isFileCut((fi as any).id) }"
                    @click="onFileRowClickWithEvent($event, fi as any)" @dblclick="onView(fi as any)"
                    draggable="true" @dragstart="onDragStartFile($event as any, fi as any)" @dragend="onDragEndAny"
                    @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                    <div class="selCell">
                      <input class="selBox" type="checkbox" :checked="isFileSelected((fi as any).id)"
                        @click.stop
                        @change="(e: any) => toggleFileSelection(fi as any, !!e?.target?.checked)" />
                    </div>
                    <div class="detailsName" :title="`${fileTypeLabel(fi.name, fi.mimeType)}${fi.mimeType ? ' • ' + fi.mimeType : ''}`">
                      <span class="icon">
                        <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                      </span>
                      <button class="nameBtn" type="button" @click.stop="selectFile(fi as any); onView(fi as any)">
                        {{ fi.name }}
                      </button>
                    </div>
                    <div class="muted">{{ formatDateLong((fi as any).updatedAt) }}</div>
                    <div class="muted" style="text-align: right">{{ formatBytes(fi.sizeBytes) }}</div>
                    <div class="muted">{{ sharingLabel((fi as any).shared) }}</div>
                  </div>
                </div>
              </template>
              <template v-else>
                <div v-for="fi in visibleSearchFiles" :key="fi.id" class="row" style="gap: 10px"
                  :class="{ selected: isFileSelected((fi as any).id), cut: isFileCut((fi as any).id) }"
                  @click="onFileRowClickWithEvent($event, fi as any)" @dblclick="onView(fi as any)"
                  draggable="true" @dragstart="onDragStartFile($event as any, fi as any)" @dragend="onDragEndAny"
                  @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                  <span class="icon">
                    <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                  </span>
                  <button class="nameBtn" type="button" @click.stop="selectFile(fi as any); onView(fi as any)">
                    {{ fi.name }}
                  </button>
                  <span class="muted">{{ formatBytes(fi.sizeBytes) }}</span>
                  <span class="muted" :title="fi.mimeType">{{ fileTypeLabel(fi.name, fi.mimeType) }}</span>
                </div>
              </template>
            </template>
            <template v-else>
              <div class="muted">Select a folder on the left.</div>
            </template>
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
              <input ref="uploadFolderInputEl" class="fileInput" type="file" webkitdirectory directory multiple @change="onUploadFolderChange" />
              <input ref="uploadZipInputEl" class="fileInput" type="file" accept=".zip,application/zip" @change="onUploadZipChange" />
              <button type="button" @click="triggerUploadPick">Choose File</button>
              <button type="button" :disabled="uploadBusy" @click="triggerUploadFolderPick">Choose Folder</button>
              <button type="button" :disabled="uploadBusy" @click="triggerUploadZipPick">Choose ZIP</button>
              <span class="filePickName muted" :title="uploadLabel">{{ uploadLabel }}</span>
              <span v-if="uploadStatus" class="muted" style="font-size: 12px">{{ uploadStatus }}</span>
              <button v-if="uploadBusy" type="button" class="danger" @click="cancelUpload">Cancel</button>
              <span class="muted" style="font-size: 12px">(Uses folder picker when supported)</span>
              <button @click="onCreateFolder">New folder</button>
              <button v-if="clipboard && selectedId !== null" @click="onPaste">
                Paste ({{ clipboard.mode }})
              </button>
              <span v-if="clipboard" class="muted">Clipboard: {{ clipboardLabel }}</span>
            </div>

            <div v-if="searchError">Search error: {{ searchError }}</div>
            <template v-else-if="searchResults">
              <div class="hr" />
              <div><strong>Search results</strong></div>
              <div class="muted">Folders ({{ searchResults.folders.length }})</div>
              <div v-for="f in searchResults.folders" :key="f.id" class="row" @click.left="selectFolder(f.id)"
                @dragover.prevent
                @dragenter.prevent="onDragEnterFolder(f.id)"
                @drop="onDropToFolder($event as any, f.id)"
                :class="{ dropTarget: dragActive && dragOverFolderId === f.id }">
                <span class="icon"><FolderIcon :size="18" :color="(f as any).color ?? null" /></span>
                <span>{{ f.name }}</span>
                <span class="muted">#{{ f.id }}</span>
              </div>

              <div class="hr" />
              <div class="muted">Files ({{ searchResults.files.length }})</div>
              <template v-if="viewMode === 'tiles'">
                <div class="fileGrid">
                  <div v-for="fi in visibleSearchFiles" :key="fi.id" class="tile"
                    :class="{ selected: isFileSelected((fi as any).id), cut: isFileCut((fi as any).id) }"
                    @click="onFileRowClickWithEvent($event, fi as any)"
                    draggable="true" @dragstart="onDragStartFile($event as any, fi as any)" @dragend="onDragEndAny"
                    @dblclick="onView(fi as any)" @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                    <div class="tileIcon">
                      <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="28" />
                    </div>
                    <div class="tileName">{{ fi.name }}</div>
                    <div class="tileMeta muted">{{ formatBytes(fi.sizeBytes) }}</div>
                  </div>
                </div>
              </template>
              <template v-else-if="viewMode === 'details'">
                <div class="detailsTable">
                  <div class="detailsHeader" style="grid-template-columns: 34px 1fr 170px 120px 120px">
                    <div class="selCell">
                      <input class="selBox" type="checkbox"
                        :checked="visibleSearchFiles.length > 0 && visibleSearchFiles.every((f: any) => isFileSelected((f as any).id))"
                        @click.stop
                        @change="(e: any) => { const checked = !!e?.target?.checked; for (const f of visibleSearchFiles as any) toggleFileSelection(f as any, checked) }" />
                    </div>
                    <div>Name</div>
                    <div>Modified</div>
                    <div style="text-align: right">File size</div>
                    <div>Sharing</div>
                  </div>
                  <div v-for="fi in visibleSearchFiles" :key="fi.id" class="detailsRow"
                    style="grid-template-columns: 34px 1fr 170px 120px 120px"
                    :class="{ selected: isFileSelected((fi as any).id), cut: isFileCut((fi as any).id) }"
                    @click="onFileRowClickWithEvent($event, fi as any)" @dblclick="onView(fi as any)"
                    draggable="true" @dragstart="onDragStartFile($event as any, fi as any)" @dragend="onDragEndAny"
                    @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                    <div class="selCell">
                      <input class="selBox" type="checkbox" :checked="isFileSelected((fi as any).id)"
                        @click.stop
                        @change="(e: any) => toggleFileSelection(fi as any, !!e?.target?.checked)" />
                    </div>
                    <div class="detailsName" :title="`${fileTypeLabel(fi.name, fi.mimeType)}${fi.mimeType ? ' • ' + fi.mimeType : ''}`">
                      <span class="icon">
                        <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                      </span>
                      <button class="nameBtn" type="button" @click.stop="selectFile(fi as any); onView(fi as any)">
                        {{ fi.name }}
                      </button>
                    </div>
                    <div class="muted">{{ formatDateLong((fi as any).updatedAt) }}</div>
                    <div class="muted" style="text-align: right">{{ formatBytes(fi.sizeBytes) }}</div>
                    <div class="muted">{{ sharingLabel((fi as any).shared) }}</div>
                  </div>
                </div>
              </template>
              <template v-else>
                <div v-for="fi in visibleSearchFiles" :key="fi.id" class="row" style="gap: 10px"
                  :class="{ selected: isFileSelected((fi as any).id), cut: isFileCut((fi as any).id) }"
                  @click="onFileRowClickWithEvent($event, fi as any)" @dblclick="onView(fi as any)"
                  draggable="true" @dragstart="onDragStartFile($event as any, fi as any)" @dragend="onDragEndAny"
                  @contextmenu.stop.prevent="openFileContextMenu($event, fi as any)">
                  <span class="icon">
                    <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                  </span>
                  <button class="nameBtn" type="button" @click.stop="selectFile(fi as any); onView(fi as any)">
                    {{ fi.name }}
                  </button>
                  <span class="muted">{{ formatBytes(fi.sizeBytes) }}</span>
                  <span class="muted" :title="fi.mimeType">{{ fileTypeLabel(fi.name, fi.mimeType) }}</span>
                </div>
              </template>
              <div class="hr"></div>
            </template>

            <div v-if="loadingChildren" class="muted">Loading…</div>
            <div v-else-if="childrenError">Error: {{ childrenError }}</div>

            <template v-else-if="children">
              <template v-if="viewMode === 'details'">
                <div class="detailsTable">
                  <div class="detailsHeader" style="grid-template-columns: 34px 1fr 170px 120px 120px">
                    <div class="selCell">
                      <input class="selBox" type="checkbox"
                        :checked="((children?.folders ?? []).length + visibleChildrenFiles.length) > 0 && (children?.folders ?? []).every((f) => isChildFolderSelected(f.id)) && visibleChildrenFiles.every((f) => isFileSelected(f.id))"
                        @click.stop
                        @change="(e: any) => { const checked = !!e?.target?.checked; for (const f of (children?.folders ?? [])) toggleChildFolderSelection({ id: f.id, name: f.name }, checked); for (const fi of visibleChildrenFiles) toggleFileSelection(fi, checked) }" />
                    </div>
                    <div>Name</div>
                    <div>Modified</div>
                    <div style="text-align: right">File size</div>
                    <div>Sharing</div>
                  </div>

                  <div v-for="f in (children.folders ?? [])" :key="`f-${f.id}`" class="detailsRow"
                    style="grid-template-columns: 34px 1fr 170px 120px 120px"
                    :class="{ selected: isChildFolderSelected(f.id), cut: isFolderCut(f.id), dropTarget: dragActive && dragOverFolderId === f.id }"
                    @click.left="onChildFolderRowClick($event, { id: f.id, name: f.name })" @dblclick.left="selectFolder(f.id)"
                    draggable="true" @dragstart="onDragStartChildFolder($event as any, { id: f.id, name: f.name })" @dragend="onDragEndAny"
                    @dragover.prevent
                    @dragenter.prevent="onDragEnterFolder(f.id)"
                    @drop="onDropToFolder($event as any, f.id)"
                    @contextmenu.stop.prevent="openFolderMenuFromEvent($event, f as any)">
                    <div class="selCell">
                      <input class="selBox" type="checkbox" :checked="isChildFolderSelected(f.id)"
                        @click.stop
                        @change="(e: any) => toggleChildFolderSelection({ id: f.id, name: f.name }, !!e?.target?.checked)" />
                    </div>
                    <div class="detailsName">
                      <span class="icon"><FolderIcon :size="18" :color="(f as any).color ?? null" /></span>
                      <button class="nameBtn" type="button" @click.left.stop="selectFolder(f.id)">
                        {{ f.name }}
                      </button>
                      <span v-if="authUser && (f as any).ownerId && (f as any).ownerId !== authUser.id" class="sharedWithMeBadge" title="Shared with you">Shared</span>
                    </div>
                    <div class="muted">{{ formatDateLong((f as any).createdAt) }}</div>
                    <div class="muted" style="text-align: right">{{ folderItemsLabel((f as any).itemsCount) }}</div>
                    <div class="muted">{{ sharingLabel((f as any).shared) }}</div>
                  </div>

                  <div v-for="fi in visibleChildrenFiles" :key="`fi-${fi.id}`" class="detailsRow"
                    style="grid-template-columns: 34px 1fr 170px 120px 120px"
                    :class="{ cut: isFileCut(fi.id), selected: isFileSelected(fi.id) }"
                    @click="onFileRowClickWithEvent($event, fi)" @dblclick="onView(fi)"
                    draggable="true" @dragstart="onDragStartFile($event as any, fi)" @dragend="onDragEndAny"
                    @contextmenu.stop.prevent="openFileContextMenu($event, fi)">
                    <div class="selCell">
                      <input class="selBox" type="checkbox" :checked="isFileSelected(fi.id)"
                        @click.stop
                        @change="(e: any) => toggleFileSelection(fi, !!e?.target?.checked)" />
                    </div>
                    <div class="detailsName" :title="`${fileTypeLabel(fi.name, fi.mimeType)}${fi.mimeType ? ' • ' + fi.mimeType : ''}`">
                      <span class="icon">
                        <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                      </span>
                      <button class="nameBtn" type="button" @click.stop="selectFile(fi); onView(fi)">
                        {{ fi.name }}
                      </button>
                    </div>
                    <div class="muted">{{ formatDateLong((fi as any).updatedAt) }}</div>
                    <div class="muted" style="text-align: right">{{ formatBytes(fi.sizeBytes) }}</div>
                    <div class="muted">{{ sharingLabel((fi as any).shared) }}</div>
                  </div>
                </div>
              </template>

              <template v-else>
                <div><strong>Subfolders</strong> <span class="muted">({{ (children.folders ?? []).length }})</span></div>
                <div v-if="(children.folders ?? []).length === 0" class="muted">(none)</div>
                <div v-else>
                  <div v-for="f in (children.folders ?? [])" :key="f.id" class="row" style="gap: 10px"
                    :class="{ selected: isChildFolderSelected(f.id), cut: isFolderCut(f.id), dropTarget: dragActive && dragOverFolderId === f.id }"
                    @click.left="onChildFolderRowClick($event, { id: f.id, name: f.name })" @dblclick.left="selectFolder(f.id)"
                    draggable="true" @dragstart="onDragStartChildFolder($event as any, { id: f.id, name: f.name })" @dragend="onDragEndAny"
                    @dragover.prevent
                    @dragenter.prevent="onDragEnterFolder(f.id)"
                    @drop="onDropToFolder($event as any, f.id)"
                    @contextmenu.stop.prevent="openFolderMenuFromEvent($event, f as any)">
                    <span class="icon"><FolderIcon :size="18" :color="(f as any).color ?? null" /></span>
                    <span>{{ f.name }}</span>
                    <span v-if="authUser && (f as any).ownerId && (f as any).ownerId !== authUser.id" class="sharedWithMeBadge" title="Shared with you">Shared</span>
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
                        :class="{ cut: isFileCut(fi.id), selected: isFileSelected(fi.id) }"
                        @click="onFileRowClickWithEvent($event, fi)" @dblclick="onView(fi)"
                        draggable="true" @dragstart="onDragStartFile($event as any, fi)" @dragend="onDragEndAny"
                        @contextmenu.stop.prevent="openFileContextMenu($event, fi)">
                        <div class="tileIcon">
                          <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="28" />
                        </div>
                        <div class="tileName">{{ fi.name }}</div>
                        <div class="tileMeta muted">{{ formatBytes(fi.sizeBytes) }}</div>
                      </div>
                    </div>
                  </template>
                  <template v-else>
                    <div v-for="fi in visibleChildrenFiles" :key="fi.id" class="row" style="gap: 10px"
                      :class="{ cut: isFileCut(fi.id), selected: isFileSelected(fi.id) }"
                      @click="onFileRowClickWithEvent($event, fi)" @dblclick="onView(fi)"
                      draggable="true" @dragstart="onDragStartFile($event as any, fi)" @dragend="onDragEndAny"
                      @contextmenu.stop.prevent="openFileContextMenu($event, fi)">
                      <span class="icon">
                        <FileIcon :name="fi.name" :mime-type="fi.mimeType" :size="18" />
                      </span>
                      <button class="nameBtn" type="button" @click.stop="selectFile(fi); onView(fi)">
                        {{ fi.name }}
                      </button>
                      <span class="muted">{{ formatBytes(fi.sizeBytes) }}</span>
                      <span class="muted" :title="fi.mimeType">{{ fileTypeLabel(fi.name, fi.mimeType) }}</span>
                    </div>
                  </template>
                </div>
              </template>
            </template>

          </div>
          </template>
        </template>
      </div>
    
      <div v-if="showDetailsPane || showPreviewPane" class="panel pane">
        <div class="panelTitle">Pane</div>
        <div class="list">
          <div v-if="!selectedFile && selectedId === null" class="card muted">Select a folder or file to see
            details/preview.
          </div>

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

              <div style="display: flex; gap: 8px; margin-top: 10px">
                <button class="cmdBtn" type="button"
                  @click="openShareForFolder(selectedId, selectedFolderName ?? ('Folder #' + selectedId))">
                  Share…
                </button>
                <button class="cmdBtn" type="button" @click="onRefreshSideDataClick">Refresh activity</button>
              </div>

              <div style="margin-top: 12px; font-weight: 700">Comments</div>
              <div v-if="commentsLoading" class="muted" style="font-size: 12px">Loading…</div>
              <div v-else-if="commentsError" class="muted" style="font-size: 12px">{{ commentsError }}</div>
              <div v-else>
                <div v-if="folderComments.length === 0" class="muted" style="font-size: 12px">No comments.</div>
                <div v-for="cmt in folderComments" :key="cmt.id"
                  style="border-top: 1px solid var(--border2); padding-top: 8px; margin-top: 8px">
                  <div style="font-size: 12px; font-weight: 600">
                    {{ cmt.user?.displayName ?? 'Unknown' }}
                    <span class="muted" style="font-weight: 400">— {{ cmt.createdAt }}</span>
                  </div>
                  <div style="font-size: 13px">{{ cmt.body }}</div>
                </div>
              </div>

              <div style="display: flex; gap: 8px; margin-top: 10px">
                <input class="input" v-model="commentText" placeholder="Add a comment…"
                  @keydown.enter.prevent="onAddComment" />
                <button class="cmdBtn" type="button" @click="onAddComment">Send</button>
              </div>

              <div style="margin-top: 12px; font-weight: 700">Activity</div>
              <div v-if="activityLoading" class="muted" style="font-size: 12px">Loading…</div>
              <div v-else-if="activityError" class="muted" style="font-size: 12px">{{ activityError }}</div>
              <div v-else>
                <div v-if="folderActivity.length === 0" class="muted" style="font-size: 12px">No activity.</div>
                <div v-for="a in folderActivity" :key="a.id"
                  style="border-top: 1px solid var(--border2); padding-top: 8px; margin-top: 8px">
                  <div style="font-size: 12px; font-weight: 600">
                    {{ a.actor?.displayName ?? 'Unknown' }}
                    <span class="muted" style="font-weight: 400">— {{ a.createdAt }}</span>
                  </div>
                  <div class="muted" style="font-size: 12px">{{ formatActivity(a) }}</div>
                </div>
              </div>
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
              <div :title="selectedFile.mimeType" style="margin-bottom: 6px">{{ fileTypeLabel(selectedFile.name, selectedFile.mimeType) }}</div>
              <div v-if="selectedFile.mimeType" class="muted" style="font-size: 12px; margin-bottom: 8px">{{ selectedFile.mimeType }}</div>
              <div class="muted">Size</div>
              <div style="margin-bottom: 8px">{{ formatBytes(selectedFile.sizeBytes) }}</div>
              <div class="muted">Id</div>
              <div style="margin-bottom: 8px">#{{ selectedFile.id }}</div>
              <button class="cmdBtn" type="button" @click="onDownloadAuthed(selectedFile)">Download</button>

              <div style="display: flex; gap: 8px; margin-top: 10px">
                <button class="cmdBtn" type="button" @click="openShareForFile(selectedFile)">Share…</button>
                <button class="cmdBtn" type="button" @click="onRefreshSideDataClick">Refresh activity</button>
              </div>

              <div style="margin-top: 12px; font-weight: 700">Comments</div>
              <div v-if="commentsLoading" class="muted" style="font-size: 12px">Loading…</div>
              <div v-else-if="commentsError" class="muted" style="font-size: 12px">{{ commentsError }}</div>
              <div v-else>
                <div v-if="fileComments.length === 0" class="muted" style="font-size: 12px">No comments.</div>
                <div v-for="cmt in fileComments" :key="cmt.id"
                  style="border-top: 1px solid var(--border2); padding-top: 8px; margin-top: 8px">
                  <div style="font-size: 12px; font-weight: 600">
                    {{ cmt.user?.displayName ?? 'Unknown' }}
                    <span class="muted" style="font-weight: 400">— {{ cmt.createdAt }}</span>
                  </div>
                  <div style="font-size: 13px">{{ cmt.body }}</div>
                </div>
              </div>

              <div style="display: flex; gap: 8px; margin-top: 10px">
                <input class="input" v-model="commentText" placeholder="Add a comment…"
                  @keydown.enter.prevent="onAddComment" />
                <button class="cmdBtn" type="button" @click="onAddComment">Send</button>
              </div>

              <div style="margin-top: 12px; font-weight: 700">Activity</div>
              <div v-if="activityLoading" class="muted" style="font-size: 12px">Loading…</div>
              <div v-else-if="activityError" class="muted" style="font-size: 12px">{{ activityError }}</div>
              <div v-else>
                <div v-if="fileActivity.length === 0" class="muted" style="font-size: 12px">No activity.</div>
                <div v-for="a in fileActivity" :key="a.id"
                  style="border-top: 1px solid var(--border2); padding-top: 8px; margin-top: 8px">
                  <div style="font-size: 12px; font-weight: 600">
                    {{ a.actor?.displayName ?? 'Unknown' }}
                    <span class="muted" style="font-weight: 400">— {{ a.createdAt }}</span>
                  </div>
                  <div class="muted" style="font-size: 12px">{{ formatActivity(a) }}</div>
                </div>
              </div>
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

    <div class="terminalDrawer" :class="{ open: terminalOpen }" @click.self="closeTerminal">
      <div class="terminalPanel" @click.stop>
        <div class="terminalHeader">
          <strong>Terminal</strong>
          <span class="muted" style="font-size: 12px">(client)</span>
          <div style="flex: 1" />
          <button type="button" @click="terminalClear" title="Clear output">Clear</button>
          <button type="button" @click="closeTerminal" title="Close">Close</button>
        </div>

        <div ref="terminalScrollEl" class="terminalBody" aria-live="polite">
          <div v-for="(l, idx) in terminalLines" :key="idx" class="terminalLine" :class="`k-${l.kind}`">
            <pre class="terminalText">{{ l.text }}</pre>
          </div>
        </div>

        <div class="terminalInputRow">
          <span class="terminalPrompt">{{ terminalPromptText }}</span>
          <input
            ref="terminalInputEl"
            class="terminalInput"
            v-model="terminalInput"
            spellcheck="false"
            :disabled="terminalBusy"
            placeholder="Type: help"
            @keydown.enter.prevent="runTerminalCommand"
            @keydown.esc.prevent="closeTerminal"
            @keydown.up.prevent="terminalHistoryUp"
            @keydown.down.prevent="terminalHistoryDown"
          />
        </div>
      </div>
    </div>
  </div>

  <ContextMenu :open="menu.open" :x="menu.x" :y="menu.y" :items="menu.items" @close="closeMenu" />

  <Dialog :open="dialog.open" :mode="dialog.open ? dialog.mode : 'confirm'" :title="dialog.open ? dialog.title : ''"
    :message="dialog.open ? dialog.message : undefined" :ok-text="dialog.open ? dialog.okText : undefined"
    :cancel-text="dialog.open ? dialog.cancelText : undefined" :danger="dialog.open ? dialog.danger : false"
    :initial-value="dialog.open ? dialog.initialValue : ''" :placeholder="dialog.open ? dialog.placeholder : undefined"
    :suffix="dialog.open ? dialog.suffix : undefined" @ok="onDialogOk" @cancel="onDialogCancel" />

  <UploadConflictDialog
    :open="uploadConflictOpen"
    :file-name="uploadConflictFileName"
    :default-choice="uploadConflictDefault"
    @choose="onUploadConflictChoose"
  />

  <div v-if="viewerOpen" class="viewerRoot" @click="closeViewer">
    <div class="viewerPanel" @click.stop>
      <div class="viewerHeader">
        <strong>{{ viewerTitle }}</strong>
        <span class="muted">{{ viewerMime }}</span>
        <button v-if="viewerFileId !== null" @click="onDownloadViewer">Download</button>
        <button style="margin-left: auto" @click="closeViewer">Close</button>
      </div>
      <div class="viewerBody">
        <div v-if="viewerDataUrl === null" class="card muted">Loading preview…</div>

        <div v-else-if="viewerOfficeKind === 'xlsx'" class="officePreview">
          <div v-if="viewerOfficeError" class="card muted">{{ viewerOfficeError }}</div>
          <template v-else>
            <div class="officeToolbar">
              <div class="muted" style="font-size: 12px">Excel preview</div>
              <select v-if="viewerXlsxSheets.length > 1" class="sheetSelect" v-model="viewerXlsxSheet"
                @change="renderXlsxSheet(viewerXlsxSheet)">
                <option v-for="s in viewerXlsxSheets" :key="s" :value="s">{{ s }}</option>
              </select>
              <div v-if="viewerXlsxTrunc && (viewerXlsxTrunc.rows || viewerXlsxTrunc.cols)" class="muted"
                style="font-size: 12px">
                Showing first {{ viewerXlsxTrunc.maxRows }} rows / {{ viewerXlsxTrunc.maxCols }} cols.
              </div>
            </div>
            <div class="officeTableWrap">
              <div v-if="viewerXlsxRows.length === 0" class="card muted">Empty sheet.</div>
              <table v-else class="officeTable">
                <tbody>
                  <tr v-for="(row, ri) in viewerXlsxRows" :key="ri">
                    <td v-for="(cell, ci) in row" :key="ci">{{ cell }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </template>
        </div>

        <div v-else-if="viewerOfficeKind === 'docx'" class="officePreview">
          <div v-if="viewerOfficeError" class="card muted">{{ viewerOfficeError }}</div>
          <div v-else class="officeDocWrap">
            <div v-if="viewerDocxHtml" class="officeDocPage" v-html="viewerDocxHtml" />
            <pre v-else class="officeDocText">{{ viewerDocxText || 'No content.' }}</pre>
          </div>
        </div>

        <div v-else-if="viewerOfficeKind === 'pptx'" class="officePreview">
          <div class="officeToolbar">
            <div class="muted" style="font-size: 12px">PowerPoint preview (beta)</div>
            <img ref="viewerPptxThumbEl" class="pptxThumb" alt="" />
            <div v-if="viewerPptxLoading" class="muted" style="font-size: 12px">Rendering…</div>
            <div v-else-if="viewerPptxNotice" class="muted" style="font-size: 12px">{{ viewerPptxNotice }}</div>
          </div>
          <div v-if="viewerOfficeError" class="card muted">{{ viewerOfficeError }}</div>
          <div v-else ref="viewerPptxResultEl" class="pptxResult" />
          <div v-if="!viewerOfficeError && !viewerPptxLoading && !viewerPptxReady" class="muted" style="font-size: 12px">
            No slides rendered.
          </div>
        </div>

        <div v-else-if="viewerIsText" class="officePreview">
          <div class="officeToolbar">
            <div class="muted" style="font-size: 12px">Text / code preview</div>
            <select class="sheetSelect" :value="viewerCodeColorMode" @change="saveCodeColorMode(($event.target as HTMLSelectElement).value as any)">
              <option value="plain">Plain</option>
              <option value="color">Colorful</option>
            </select>
            <div v-if="viewerTextNotice" class="muted" style="font-size: 12px">{{ viewerTextNotice }}</div>
          </div>
          <pre v-if="viewerCodeColorMode === 'plain'" class="codePreview">{{ viewerText }}</pre>
          <pre v-else class="codePreview"><code class="hljs" v-html="viewerHighlightedHtml || viewerText"></code></pre>
        </div>

        <iframe v-else-if="viewerMime.includes('pdf')" :src="viewerDataUrl"
          style="width: 100%; height: 100%; border: 0" />
        <img v-else-if="viewerMime.startsWith('image/')" :src="viewerDataUrl"
          style="max-width: 100%; max-height: 100%; display: block; margin: 0 auto" />
        <video v-else-if="viewerMime.startsWith('video/')" :src="viewerDataUrl" controls
          style="width: 100%; height: 100%; background: black" />
        <div v-else-if="viewerMime.startsWith('audio/')" style="padding: 18px">
          <audio :src="viewerDataUrl" controls style="width: 100%" />
        </div>
        <div v-else class="card muted">
          Preview tidak tersedia untuk tipe ini ({{ viewerMime }}).
          <div style="margin-top: 10px">
            <button v-if="viewerFileId !== null" @click="onDownloadViewer">Download</button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
