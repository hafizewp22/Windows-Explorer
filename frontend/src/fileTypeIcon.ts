export function fileTypeIcon(name: string, mimeType?: string | null): string {
  const n = (name ?? '').toLowerCase().trim()
  const mime = (mimeType ?? '').toLowerCase().trim()

  // MIME-first
  if (mime.startsWith('image/')) return '🖼️'
  if (mime.startsWith('video/')) return '🎞️'
  if (mime.startsWith('audio/')) return '🎵'
  if (mime.includes('pdf')) return '📕'

  if (mime.includes('zip') || mime.includes('rar') || mime.includes('7z') || mime.includes('tar') || mime.includes('gzip')) {
    return '🗜️'
  }

  if (mime.includes('json')) return '🧾'
  if (mime.includes('xml')) return '🧾'

  if (mime.startsWith('text/')) {
    if (n.endsWith('.md')) return '📝'
    if (n.endsWith('.csv')) return '📊'
    if (n.endsWith('.log')) return '🧾'
    return '📄'
  }

  // Extension fallback
  const ext = n.includes('.') ? n.split('.').pop() ?? '' : ''
  switch (ext) {
    case 'png':
    case 'jpg':
    case 'jpeg':
    case 'gif':
    case 'webp':
    case 'bmp':
    case 'svg':
      return '🖼️'
    case 'pdf':
      return '📕'
    case 'txt':
    case 'md':
    case 'rtf':
      return '📄'
    case 'csv':
    case 'tsv':
      return '📊'
    case 'xls':
    case 'xlsx':
      return '📊'
    case 'doc':
    case 'docx':
      return '🧾'
    case 'ppt':
    case 'pptx':
      return '📽️'
    case 'zip':
    case 'rar':
    case '7z':
    case 'tar':
    case 'gz':
      return '🗜️'
    case 'js':
    case 'ts':
    case 'tsx':
    case 'jsx':
    case 'go':
    case 'py':
    case 'java':
    case 'cs':
    case 'rb':
    case 'php':
    case 'rs':
      return '💻'
    case 'html':
    case 'css':
      return '🌐'
    default:
      return '📄'
  }
}
