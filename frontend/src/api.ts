export type FolderNode = { id: number; name: string; children: FolderNode[] }
type RawFolderNode = { id: number; name: string; children?: RawFolderNode[] | null }
export type Folder = { id: number; parentId: number | null; name: string }
export type FileItem = { id: number; folderId: number; name: string; sizeBytes: number; mimeType: string }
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

export async function fetchTree(): Promise<FolderNode[]> {
  const res = await fetch(`${BASE_URL}/api/tree`)
  if (!res.ok) throw new Error(`tree: ${res.status}`)
  const raw: RawFolderNode[] = await res.json()
  return normalizeTree(raw)
}

function normalizeTree(nodes: RawFolderNode[]): FolderNode[] {
  return nodes.map((n) => ({
    id: n.id,
    name: n.name,
    children: normalizeTree(n.children ?? [])
  }))
}

export async function fetchChildren(folderId: number): Promise<ChildrenResponse> {
  const res = await fetch(`${BASE_URL}/api/folders/${folderId}/children`)
  if (!res.ok) throw new Error(`children: ${res.status}`)
  const raw: RawChildrenResponse = await res.json()
  return {
    folderId: raw.folderId,
    folders: raw.folders ?? [],
    files: raw.files ?? []
  }
}

export async function renameFolder(folderId: number, name: string): Promise<void> {
  const res = await fetch(`${BASE_URL}/api/folders/${folderId}/rename`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name })
  })
  if (!res.ok) throw new Error(`rename folder: ${res.status}`)
}

export async function deleteFolder(folderId: number): Promise<void> {
  const res = await fetch(`${BASE_URL}/api/folders/${folderId}`, {
    method: 'DELETE'
  })
  if (!res.ok) throw new Error(`delete folder: ${res.status}`)
}

export async function createFolder(parentId: number | null, name: string): Promise<{ id: number }> {
  const res = await fetch(`${BASE_URL}/api/folders`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ parentId, name })
  })
  if (!res.ok) throw new Error(`create folder: ${res.status}`)
  return res.json()
}

export async function reorderFolder(folderId: number, direction: 'up' | 'down'): Promise<void> {
  const res = await fetch(`${BASE_URL}/api/folders/${folderId}/reorder`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ direction })
  })
  if (!res.ok) throw new Error(`reorder folder: ${res.status}`)
}

export async function uploadFile(folderId: number, file: File): Promise<{ id: number }> {
  const fd = new FormData()
  fd.append('file', file)

  const res = await fetch(`${BASE_URL}/api/folders/${folderId}/upload`, {
    method: 'POST',
    body: fd
  })
  if (!res.ok) throw new Error(`upload: ${res.status}`)
  return res.json()
}

export function downloadUrl(fileId: number): string {
  return `${BASE_URL}/api/files/${fileId}/download`
}

export async function fetchFileBase64(fileId: number): Promise<FileBase64> {
  const res = await fetch(`${BASE_URL}/api/files/${fileId}/base64`)
  if (!res.ok) throw new Error(`base64: ${res.status}`)
  return res.json()
}

export async function moveFile(fileId: number, folderId: number): Promise<void> {
  const res = await fetch(`${BASE_URL}/api/files/${fileId}/move`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ folderId })
  })
  if (!res.ok) throw new Error(`move: ${res.status}`)
}

export async function copyFile(fileId: number, folderId: number): Promise<{ id: number }> {
  const res = await fetch(`${BASE_URL}/api/files/${fileId}/copy`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ folderId })
  })
  if (!res.ok) throw new Error(`copy: ${res.status}`)
  return res.json()
}

export async function renameFile(fileId: number, name: string): Promise<void> {
  const res = await fetch(`${BASE_URL}/api/files/${fileId}/rename`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name })
  })
  if (!res.ok) throw new Error(`rename: ${res.status}`)
}

export async function deleteFile(fileId: number): Promise<void> {
  const res = await fetch(`${BASE_URL}/api/files/${fileId}`, {
    method: 'DELETE'
  })
  if (!res.ok) throw new Error(`delete: ${res.status}`)
}

export async function searchAll(q: string, limit = 50): Promise<SearchResponse> {
  const url = new URL(`${BASE_URL}/api/search`)
  url.searchParams.set('q', q)
  url.searchParams.set('limit', String(limit))

  const res = await fetch(url.toString())
  if (!res.ok) throw new Error(`search: ${res.status}`)
  return res.json()
}
