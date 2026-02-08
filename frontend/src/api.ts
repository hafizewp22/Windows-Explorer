export type FolderNode = { id: number; name: string; ownerId: number; color?: string | null; children: FolderNode[] }
type RawFolderNode = { id: number; name: string; ownerId?: number | null; color?: string | null; children?: RawFolderNode[] | null }
export type Folder = {
  id: number
  parentId: number | null
  name: string
  ownerId?: number
  color?: string | null
  createdAt?: string
  itemsCount?: number
  shared?: boolean
}
export type FileItem = {
  id: number
  folderId: number
  name: string
  ownerId?: number
  sizeBytes: number
  mimeType: string
  updatedAt?: string
  shared?: boolean
}
export type ChildrenResponse = { folderId: number; folders: Folder[]; files: FileItem[] }
type RawChildrenResponse = { folderId: number; folders?: Folder[] | null; files?: FileItem[] | null }

export type FileBase64 = {
  id: number
  folderId: number
  name: string
  sizeBytes: number
  mimeType: string
  base64: string
}

export type SearchResponse = {
  folders: Array<{ id: number; parentId: number | null; name: string }>
  files: Array<{ id: number; folderId: number; name: string; sizeBytes: number; mimeType: string }>
}

const BASE_URL = (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/$/, '')

let authToken: string | null = null

export class RequestTimeoutError extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'RequestTimeoutError'
  }
}

class RequestAbortedError extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'AbortError'
  }
}

function mergeAbortSignals(signals: Array<AbortSignal | undefined | null>): AbortSignal {
  const active = signals.filter(Boolean) as AbortSignal[]
  if (active.length === 0) return new AbortController().signal
  if (active.length === 1) return active[0]

  const controller = new AbortController()
  const onAbort = () => {
    try {
      controller.abort()
    } catch {
      // ignore
    }
  }
  for (const s of active) {
    if (s.aborted) {
      onAbort()
      break
    }
    try {
      s.addEventListener('abort', onAbort, { once: true })
    } catch {
      // ignore
    }
  }
  return controller.signal
}

type UploadProgress = { loaded: number; total?: number }

async function xhrUploadJson<T>(
  url: string,
  formData: FormData,
  opts?: {
    signal?: AbortSignal
    timeoutMs?: number
    onProgress?: (p: UploadProgress) => void
  }
): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', url, true)
    if (authToken) xhr.setRequestHeader('Authorization', `Bearer ${authToken}`)
    xhr.responseType = 'text'

    if (typeof opts?.timeoutMs === 'number' && opts.timeoutMs > 0) {
      xhr.timeout = opts.timeoutMs
    }

    let abortedBySignal = false
    const onAbort = () => {
      abortedBySignal = true
      try {
        xhr.abort()
      } catch {
        // ignore
      }
    }
    if (opts?.signal) {
      if (opts.signal.aborted) {
        onAbort()
      } else {
        try {
          opts.signal.addEventListener('abort', onAbort, { once: true })
        } catch {
          // ignore
        }
      }
    }

    if (xhr.upload && typeof opts?.onProgress === 'function') {
      xhr.upload.onprogress = (ev) => {
        try {
          const total = ev.lengthComputable ? ev.total : undefined
          opts.onProgress?.({ loaded: ev.loaded, total })
        } catch {
          // ignore
        }
      }
    }

    xhr.onerror = () => {
      reject(new Error('network error'))
    }
    xhr.onabort = () => {
      reject(new RequestAbortedError('aborted'))
    }
    xhr.ontimeout = () => {
      reject(new RequestTimeoutError(`request timed out after ${Math.round((opts?.timeoutMs ?? 0) / 1000)}s`))
    }
    xhr.onload = () => {
      const status = xhr.status
      const text = xhr.responseText ?? ''

      if (abortedBySignal) {
        reject(new RequestAbortedError('aborted'))
        return
      }

      if (status >= 200 && status < 300) {
        try {
          resolve(text ? (JSON.parse(text) as T) : ({} as T))
        } catch {
          // some endpoints might respond without JSON
          resolve({} as T)
        }
        return
      }

      // Try to extract API error message.
      let msg: string | null = null
      try {
        const parsed: any = text ? JSON.parse(text) : null
        msg = typeof parsed?.error === 'string' ? parsed.error : null
      } catch {
        msg = null
      }
      if (!msg) msg = text?.trim() ? text.trim() : null
      reject(new Error(`${status}${msg ? ` (${msg})` : ''}`))
    }

    try {
      xhr.send(formData)
    } catch (e) {
      reject(e)
    }
  })
}

export function setAuthToken(token: string | null) {
  authToken = token
  try {
    if (token) localStorage.setItem('token', token)
    else localStorage.removeItem('token')
  } catch {
    // ignore
  }
}

export function loadAuthToken(): string | null {
  try {
    const t = localStorage.getItem('token')
    authToken = t
    return t
  } catch {
    authToken = null
    return null
  }
}

async function apiFetch(input: string, init?: RequestInit) {
  const headers = new Headers(init?.headers ?? {})
  if (authToken) headers.set('Authorization', `Bearer ${authToken}`)
  const res = await fetch(input, { ...init, headers })
  if (res.status === 401) {
    // token expired/invalid
    setAuthToken(null)
  }
  return res
}

async function readErrorMessage(res: Response): Promise<string | null> {
  try {
    const ct = (res.headers.get('content-type') ?? '').toLowerCase()
    if (ct.includes('application/json')) {
      const data: any = await res.json()
      const msg = typeof data?.error === 'string' ? data.error : null
      return msg && msg.trim() ? msg.trim() : null
    }
    const txt = await res.text()
    return txt && txt.trim() ? txt.trim() : null
  } catch {
    return null
  }
}

export type AuthUser = { id: number; email: string; displayName: string; codeColorMode?: 'plain' | 'color' }

export async function login(email: string, password: string): Promise<{ token: string; user: AuthUser }> {
  const res = await fetch(`${BASE_URL}/api/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password })
  })
  if (!res.ok) throw new Error(`login: ${res.status}`)
  const data = await res.json()
  if (data?.token) setAuthToken(data.token)
  return data
}

export async function register(email: string, displayName: string, password: string): Promise<{ token: string; user: AuthUser }> {
  const res = await fetch(`${BASE_URL}/api/auth/register`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, displayName, password })
  })
  if (!res.ok) throw new Error(`register: ${res.status}`)
  const data = await res.json()
  if (data?.token) setAuthToken(data.token)
  return data
}

export async function me(): Promise<AuthUser> {
  const res = await apiFetch(`${BASE_URL}/api/auth/me`)
  if (!res.ok) throw new Error(`me: ${res.status}`)
  return res.json()
}

export type UserListItem = AuthUser

export async function listUsers(q = ''): Promise<UserListItem[]> {
  const query = q.trim()
  const url = `${BASE_URL}/api/users${query ? `?q=${encodeURIComponent(query)}` : ''}`
  const res = await apiFetch(url)
  if (!res.ok) throw new Error(`users: ${res.status}`)
  return res.json()
}

export type ShareItem = { userId: number; permission: 'view' | 'edit'; user?: AuthUser }

export type PublicLinkInfo = { enabled: boolean; token?: string; url?: string }

export async function listFolderShares(folderId: number): Promise<ShareItem[]> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/shares`)
  if (!res.ok) throw new Error(`folder shares: ${res.status}`)
  return res.json()
}

export async function shareFolder(folderId: number, userId: number, permission: 'view' | 'edit'): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/shares`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ userId, permission })
  })
  if (!res.ok) throw new Error(`share folder: ${res.status}`)
}

export async function unshareFolder(folderId: number, userId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/shares/${userId}`, {
    method: 'DELETE'
  })
  if (!res.ok) throw new Error(`unshare folder: ${res.status}`)
}

export async function listFileShares(fileId: number): Promise<ShareItem[]> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/shares`)
  if (!res.ok) throw new Error(`file shares: ${res.status}`)
  return res.json()
}

export async function shareFile(fileId: number, userId: number, permission: 'view' | 'edit'): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/shares`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ userId, permission })
  })
  if (!res.ok) throw new Error(`share file: ${res.status}`)
}

export async function unshareFile(fileId: number, userId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/shares/${userId}`, {
    method: 'DELETE'
  })
  if (!res.ok) throw new Error(`unshare file: ${res.status}`)
}

export async function getFilePublicLink(fileId: number): Promise<PublicLinkInfo> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/public-link`)
  if (!res.ok) throw new Error(`file public link: ${res.status}`)
  return res.json()
}

export async function enableFilePublicLink(fileId: number): Promise<PublicLinkInfo> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/public-link`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ permission: 'view' })
  })
  if (!res.ok) throw new Error(`enable file public link: ${res.status}`)
  return res.json()
}

export async function disableFilePublicLink(fileId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/public-link`, { method: 'DELETE' })
  if (!res.ok) throw new Error(`disable file public link: ${res.status}`)
}

export async function getFolderPublicLink(folderId: number): Promise<PublicLinkInfo> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/public-link`)
  if (!res.ok) throw new Error(`folder public link: ${res.status}`)
  return res.json()
}

export async function enableFolderPublicLink(folderId: number): Promise<PublicLinkInfo> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/public-link`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ permission: 'view' })
  })
  if (!res.ok) throw new Error(`enable folder public link: ${res.status}`)
  return res.json()
}

export async function disableFolderPublicLink(folderId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/public-link`, { method: 'DELETE' })
  if (!res.ok) throw new Error(`disable folder public link: ${res.status}`)
}

export type CommentItem = { id: number; body: string; createdAt: string; user?: AuthUser }

export async function listFolderComments(folderId: number): Promise<CommentItem[]> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/comments`)
  if (!res.ok) throw new Error(`folder comments: ${res.status}`)
  return res.json()
}

export async function addFolderComment(folderId: number, body: string): Promise<{ id: number }> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/comments`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ body })
  })
  if (!res.ok) throw new Error(`add folder comment: ${res.status}`)
  return res.json()
}

export async function listFileComments(fileId: number): Promise<CommentItem[]> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/comments`)
  if (!res.ok) throw new Error(`file comments: ${res.status}`)
  return res.json()
}

export async function addFileComment(fileId: number, body: string): Promise<{ id: number }> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/comments`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ body })
  })
  if (!res.ok) throw new Error(`add file comment: ${res.status}`)
  return res.json()
}

export type ActivityEntry = {
  id: number
  resourceType: 'folder' | 'file'
  resourceId: number
  action: string
  createdAt: string
  actor?: AuthUser
  details: any
}

export async function listNotifications(opts?: { since?: string; limit?: number; includeSelf?: boolean }): Promise<ActivityEntry[]> {
  const params = new URLSearchParams()
  if (opts?.since) params.set('since', opts.since)
  if (opts?.limit) params.set('limit', String(opts.limit))
  if (opts?.includeSelf) params.set('includeSelf', 'true')
  const qs = params.toString()
  const url = `${BASE_URL}/api/notifications${qs ? `?${qs}` : ''}`

  const res = await apiFetch(url)
  if (!res.ok) throw new Error(`notifications: ${res.status}`)
  return res.json()
}

export async function listFolderActivity(folderId: number): Promise<ActivityEntry[]> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/activity`)
  if (!res.ok) throw new Error(`folder activity: ${res.status}`)
  return res.json()
}

export async function listFileActivity(fileId: number): Promise<ActivityEntry[]> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/activity`)
  if (!res.ok) throw new Error(`file activity: ${res.status}`)
  return res.json()
}

export async function fetchTree(): Promise<FolderNode[]> {
  const res = await apiFetch(`${BASE_URL}/api/tree`)
  if (!res.ok) throw new Error(`tree: ${res.status}`)
  const raw: RawFolderNode[] = await res.json()
  return normalizeTree(raw)
}

export async function fetchTreeScoped(scope?: 'all' | 'owned' | 'shared'): Promise<FolderNode[]> {
  const qs = scope ? `?scope=${encodeURIComponent(scope)}` : ''
  const res = await apiFetch(`${BASE_URL}/api/tree${qs}`)
  if (!res.ok) throw new Error(`tree: ${res.status}`)
  const raw: RawFolderNode[] = await res.json()
  return normalizeTree(raw)
}

export async function listSharedFiles(): Promise<FileItem[]> {
  const res = await apiFetch(`${BASE_URL}/api/shared/files`)
  if (!res.ok) throw new Error(`shared files: ${res.status}`)
  return res.json()
}

function normalizeTree(nodes: RawFolderNode[]): FolderNode[] {
  return nodes.map((n) => ({
    id: n.id,
    name: n.name,
    ownerId: Number(n.ownerId ?? 0),
    color: n.color ?? null,
    children: normalizeTree(n.children ?? [])
  }))
}

export async function setFolderColor(folderId: number, color: string | null): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/color`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ color })
  })
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`set folder color: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
}

export async function updateMyPreferences(prefs: { codeColorMode: 'plain' | 'color' }): Promise<AuthUser> {
  const res = await apiFetch(`${BASE_URL}/api/me/preferences`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(prefs)
  })
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`update preferences: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
  return res.json()
}

export async function fetchChildren(folderId: number): Promise<ChildrenResponse> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/children`)
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`children: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
  const raw: RawChildrenResponse = await res.json()
  return {
    folderId: raw.folderId,
    folders: raw.folders ?? [],
    files: raw.files ?? []
  }
}

export async function renameFolder(folderId: number, name: string): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/rename`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name })
  })
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`rename folder: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
}

export async function deleteFolder(folderId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}`, {
    method: 'DELETE'
  })
  if (!res.ok) throw new Error(`delete folder: ${res.status}`)
}

export async function createFolder(parentId: number | null, name: string): Promise<{ id: number }> {
  const res = await apiFetch(`${BASE_URL}/api/folders`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ parentId, name })
  })
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`create folder: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
  return res.json()
}

export async function reorderFolder(folderId: number, direction: 'up' | 'down'): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/reorder`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ direction })
  })
  if (!res.ok) throw new Error(`reorder folder: ${res.status}`)
}

export async function moveFolder(folderId: number, parentId: number | null): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/move`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ parentId })
  })
  if (!res.ok) throw new Error(`move folder: ${res.status}`)
}

export async function uploadFile(
  folderId: number,
  file: File,
  opts?: { signal?: AbortSignal; name?: string; conflict?: 'error' | 'replace' | 'keep_both'; timeoutMs?: number }
): Promise<{ id: number; name?: string }> {
  const fd = new FormData()
  fd.append('file', file)
  if (opts?.name) fd.append('name', opts.name)
  if (opts?.conflict) fd.append('conflict', opts.conflict)

  // Avoid hanging forever on a stalled connection.
  // Conservative default assumes ~2 Mbps minimum upstream.
  const assumedBytesPerSec = 0.25 * 1024 * 1024
  const defaultTimeoutMs = Math.max(2 * 60_000, Math.min(30 * 60_000, Math.ceil((file.size / assumedBytesPerSec) * 1000) + 60_000))
  const timeoutMs = typeof opts?.timeoutMs === 'number' && opts.timeoutMs > 0 ? opts.timeoutMs : defaultTimeoutMs

  let timeoutFired = false
  const timeoutCtrl = new AbortController()
  const timeoutId = window.setTimeout(() => {
    timeoutFired = true
    try {
      timeoutCtrl.abort()
    } catch {
      // ignore
    }
  }, timeoutMs)
  const signal = mergeAbortSignals([opts?.signal, timeoutCtrl.signal])

  let res: Response
  try {
    res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/upload`, {
      method: 'POST',
      body: fd,
      signal
    })
  } catch (e: any) {
    if (timeoutFired && !(opts?.signal?.aborted)) throw new RequestTimeoutError(`upload timed out after ${Math.round(timeoutMs / 1000)}s`)
    throw e
  } finally {
    window.clearTimeout(timeoutId)
  }
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`upload: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
  return res.json()
}

export async function uploadFileWithProgress(
  folderId: number,
  file: File,
  opts?: {
    signal?: AbortSignal
    name?: string
    conflict?: 'error' | 'replace' | 'keep_both'
    timeoutMs?: number
    onProgress?: (p: UploadProgress) => void
  }
): Promise<{ id: number; name?: string }> {
  const fd = new FormData()
  fd.append('file', file)
  if (opts?.name) fd.append('name', opts.name)
  if (opts?.conflict) fd.append('conflict', opts.conflict)

  const assumedBytesPerSec = 0.25 * 1024 * 1024
  const defaultTimeoutMs = Math.max(2 * 60_000, Math.min(30 * 60_000, Math.ceil((file.size / assumedBytesPerSec) * 1000) + 60_000))
  const timeoutMs = typeof opts?.timeoutMs === 'number' && opts.timeoutMs > 0 ? opts.timeoutMs : defaultTimeoutMs

  try {
    return await xhrUploadJson<{ id: number; name?: string }>(`${BASE_URL}/api/folders/${folderId}/upload`, fd, {
      signal: opts?.signal,
      timeoutMs,
      onProgress: opts?.onProgress
    })
  } catch (e: any) {
    // Normalize error message to match existing parsing.
    if (e instanceof RequestTimeoutError) throw e
    if (e?.name === 'AbortError') throw e
    throw new Error(`upload: ${String(e?.message ?? e)}`)
  }
}

export async function uploadZipExtract(
  folderId: number,
  zipFile: File,
  opts?: { signal?: AbortSignal; conflict?: 'error' | 'replace' | 'keep_both'; timeoutMs?: number }
): Promise<{ jobId: string }> {
  const fd = new FormData()
  fd.append('file', zipFile)
  if (opts?.conflict) fd.append('conflict', opts.conflict)

  // ZIP upload includes server-side extraction; allow more time.
  const assumedBytesPerSec = 0.25 * 1024 * 1024
  const defaultTimeoutMs = Math.max(10 * 60_000, Math.min(60 * 60_000, Math.ceil((zipFile.size / assumedBytesPerSec) * 1000) + 5 * 60_000))
  const timeoutMs = typeof opts?.timeoutMs === 'number' && opts.timeoutMs > 0 ? opts.timeoutMs : defaultTimeoutMs

  let timeoutFired = false
  const timeoutCtrl = new AbortController()
  const timeoutId = window.setTimeout(() => {
    timeoutFired = true
    try {
      timeoutCtrl.abort()
    } catch {
      // ignore
    }
  }, timeoutMs)
  const signal = mergeAbortSignals([opts?.signal, timeoutCtrl.signal])

  let res: Response
  try {
    res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/upload-zip`, {
      method: 'POST',
      body: fd,
      signal
    })
  } catch (e: any) {
    if (timeoutFired && !(opts?.signal?.aborted)) throw new RequestTimeoutError(`upload zip timed out after ${Math.round(timeoutMs / 1000)}s`)
    throw e
  } finally {
    window.clearTimeout(timeoutId)
  }
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`upload zip: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
  return res.json()
}

export async function uploadZipExtractWithProgress(
  folderId: number,
  zipFile: File,
  opts?: {
    signal?: AbortSignal
    conflict?: 'error' | 'replace' | 'keep_both'
    timeoutMs?: number
    onProgress?: (p: UploadProgress) => void
  }
): Promise<{ jobId: string }> {
  const fd = new FormData()
  fd.append('file', zipFile)
  if (opts?.conflict) fd.append('conflict', opts.conflict)

  const assumedBytesPerSec = 0.25 * 1024 * 1024
  const defaultTimeoutMs = Math.max(10 * 60_000, Math.min(60 * 60_000, Math.ceil((zipFile.size / assumedBytesPerSec) * 1000) + 5 * 60_000))
  const timeoutMs = typeof opts?.timeoutMs === 'number' && opts.timeoutMs > 0 ? opts.timeoutMs : defaultTimeoutMs

  try {
    return await xhrUploadJson<{ jobId: string }>(
      `${BASE_URL}/api/folders/${folderId}/upload-zip`,
      fd,
      { signal: opts?.signal, timeoutMs, onProgress: opts?.onProgress }
    )
  } catch (e: any) {
    if (e instanceof RequestTimeoutError) throw e
    if (e?.name === 'AbortError') throw e
    throw new Error(`upload zip: ${String(e?.message ?? e)}`)
  }
}

export type ZipUploadJob = {
  id: string
  folderId: number
  status: 'queued' | 'extracting' | 'done' | 'error'
  error?: string
  conflictMode: string
  totalEntries: number
  doneEntries: number
  totalBytes: number
  doneBytes: number
  foldersCreated: number
  filesUploaded: number
  createdAt: string
  updatedAt: string
  finishedAt?: string
}

export async function getZipUploadJob(jobId: string, opts?: { signal?: AbortSignal }): Promise<ZipUploadJob> {
  const id = encodeURIComponent(jobId)
  const res = await apiFetch(`${BASE_URL}/api/upload-jobs/${id}`, { signal: opts?.signal })
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`upload job: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
  return res.json()
}

export function downloadUrl(fileId: number): string {
  return `${BASE_URL}/api/files/${fileId}/download`
}

export async function downloadFileBlob(fileId: number): Promise<{ blob: Blob; filename: string; mimeType: string }> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/download`)
  if (!res.ok) throw new Error(`download: ${res.status}`)
  const mimeType = res.headers.get('content-type') ?? 'application/octet-stream'
  const cd = res.headers.get('content-disposition') ?? ''
  const m = /filename="?([^";]+)"?/i.exec(cd)
  const filename = m?.[1] ?? `file-${fileId}`
  const blob = await res.blob()
  return { blob, filename, mimeType }
}

export async function fetchFileBase64(fileId: number): Promise<FileBase64> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/base64`)
  if (!res.ok) throw new Error(`base64: ${res.status}`)
  return res.json()
}

export async function fetchFileMeta(fileId: number): Promise<FileItem> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/meta`)
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`file meta: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
  return res.json()
}

export async function moveFile(fileId: number, folderId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/move`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ folderId })
  })
  if (!res.ok) throw new Error(`move: ${res.status}`)
}

export async function copyFile(fileId: number, folderId: number): Promise<{ id: number }> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/copy`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ folderId })
  })
  if (!res.ok) throw new Error(`copy: ${res.status}`)
  return res.json()
}

export async function renameFile(fileId: number, name: string): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/rename`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name })
  })
  if (!res.ok) throw new Error(`rename: ${res.status}`)
}

export async function deleteFile(fileId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}`, {
    method: 'DELETE'
  })
  if (!res.ok) throw new Error(`delete: ${res.status}`)
}

export async function searchAll(q: string, limit = 50): Promise<SearchResponse> {
  const params = new URLSearchParams()
  params.set('q', q)
  params.set('limit', String(limit))
  const res = await apiFetch(`${BASE_URL}/api/search?${params.toString()}`)
  if (!res.ok) throw new Error(`search: ${res.status}`)
  return res.json()
}

export type TrashFolderItem = {
  id: number
  parentId: number | null
  name: string
  deletedAt: string
  deletedBy: number | null
}

export type TrashFileItem = {
  id: number
  folderId: number
  name: string
  mimeType: string
  sizeBytes: number
  deletedAt: string
  deletedBy: number | null
}

export type TrashResponse = { folders: TrashFolderItem[]; files: TrashFileItem[] }

export async function listTrash(limit = 200): Promise<TrashResponse> {
  const url = `${BASE_URL}/api/trash?limit=${encodeURIComponent(String(limit))}`
  const res = await apiFetch(url)
  if (!res.ok) throw new Error(`trash: ${res.status}`)
  return res.json()
}

export async function restoreFolder(folderId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/restore`, { method: 'POST' })
  if (!res.ok) throw new Error(`restore folder: ${res.status}`)
}

export async function restoreFolderWithConflict(folderId: number, conflict?: 'keep_both'): Promise<void> {
  const q = conflict ? `?conflict=${encodeURIComponent(conflict)}` : ''
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/restore${q}`, { method: 'POST' })
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`restore folder: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
}

export async function deleteFolderPermanent(folderId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/folders/${folderId}/permanent`, { method: 'DELETE' })
  if (!res.ok) throw new Error(`delete folder permanent: ${res.status}`)
}

export async function restoreFile(fileId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/restore`, { method: 'POST' })
  if (!res.ok) throw new Error(`restore file: ${res.status}`)
}

export async function restoreFileWithConflict(fileId: number, conflict?: 'keep_both'): Promise<void> {
  const q = conflict ? `?conflict=${encodeURIComponent(conflict)}` : ''
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/restore${q}`, { method: 'POST' })
  if (!res.ok) {
    const msg = await readErrorMessage(res)
    throw new Error(`restore file: ${res.status}${msg ? ` (${msg})` : ''}`)
  }
}

export async function deleteFilePermanent(fileId: number): Promise<void> {
  const res = await apiFetch(`${BASE_URL}/api/files/${fileId}/permanent`, { method: 'DELETE' })
  if (!res.ok) throw new Error(`delete file permanent: ${res.status}`)
}
