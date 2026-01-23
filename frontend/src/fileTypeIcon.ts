export type FileKind =
  | 'word'
  | 'excel'
  | 'powerpoint'
  | 'pdf'
  | 'image'
  | 'video'
  | 'audio'
  | 'archive'
  | 'code'
  | 'web'
  | 'data'
  | 'config'
  | 'font'
  | 'app'
  | 'disk'
  | 'book'
  | 'text'
  | 'unknown'

function extOf(name: string) {
  const n = (name ?? '').toLowerCase().trim()
  const i = n.lastIndexOf('.')
  if (i <= 0 || i === n.length - 1) return ''
  return n.slice(i + 1)
}

export function fileTypeKind(name: string, mimeType?: string | null): FileKind {
  const n = (name ?? '').toLowerCase().trim()
  const mime = (mimeType ?? '').toLowerCase().trim()
  const ext = extOf(n)

  // MIME-first
  if (mime.startsWith('image/')) return 'image'
  if (mime.startsWith('video/')) return 'video'
  if (mime.startsWith('audio/')) return 'audio'
  if (mime.includes('pdf')) return 'pdf'

  // Office (MIME)
  if (
    mime.includes('spreadsheet') ||
    mime.includes('ms-excel') ||
    mime.includes('vnd.ms-excel') ||
    mime.includes('officedocument.spreadsheetml')
  ) {
    return 'excel'
  }
  if (mime.includes('msword') || mime.includes('vnd.ms-word') || mime.includes('officedocument.wordprocessingml')) {
    return 'word'
  }
  if (
    mime.includes('ms-powerpoint') ||
    mime.includes('vnd.ms-powerpoint') ||
    mime.includes('officedocument.presentationml') ||
    mime.includes('presentation')
  ) {
    return 'powerpoint'
  }

  // Archives (MIME)
  if (mime.includes('zip') || mime.includes('rar') || mime.includes('7z') || mime.includes('tar') || mime.includes('gzip')) {
    return 'archive'
  }

  // Data/config (MIME)
  if (mime.includes('json') || mime.includes('xml') || mime.includes('yaml') || mime.includes('yml') || mime.includes('toml')) return 'config'
  if (mime.startsWith('text/')) {
    if (n.endsWith('.csv') || n.endsWith('.tsv')) return 'excel'
    return 'text'
  }

  // Extension fallback
  switch (ext) {
    // images
    case 'png':
    case 'jpg':
    case 'jpeg':
    case 'gif':
    case 'webp':
    case 'bmp':
    case 'svg':
    case 'heic':
    case 'tif':
    case 'tiff':
    case 'psd':
    case 'ai':
      return 'image'

    // documents
    case 'pdf':
      return 'pdf'
    case 'doc':
    case 'docx':
    case 'docm':
      return 'word'
    case 'xls':
    case 'xlsx':
    case 'xlsm':
    case 'csv':
    case 'tsv':
    case 'numbers':
      return 'excel'
    case 'ppt':
    case 'pptx':
    case 'pptm':
    case 'key':
      return 'powerpoint'

    // archives
    case 'zip':
    case 'rar':
    case '7z':
    case 'tar':
    case 'gz':
    case 'bz2':
    case 'xz':
      return 'archive'

    // media
    case 'mp4':
    case 'mkv':
    case 'avi':
    case 'mov':
    case 'webm':
      return 'video'
    case 'mp3':
    case 'wav':
    case 'flac':
    case 'aac':
    case 'm4a':
    case 'ogg':
      return 'audio'

    // code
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
    case 'c':
    case 'cpp':
    case 'h':
    case 'hpp':
    case 'kt':
    case 'swift':
      return 'code'

    // web
    case 'html':
    case 'css':
    case 'scss':
    case 'sass':
      return 'web'

    // config/data
    case 'json':
    case 'yaml':
    case 'yml':
    case 'toml':
    case 'ini':
    case 'conf':
    case 'env':
      return 'config'
    case 'sql':
      return 'data'

    // fonts
    case 'ttf':
    case 'otf':
    case 'woff':
    case 'woff2':
      return 'font'

    // executables/scripts
    case 'exe':
    case 'msi':
    case 'bat':
    case 'cmd':
    case 'sh':
    case 'ps1':
      return 'app'

    // disk images
    case 'iso':
    case 'img':
    case 'dmg':
      return 'disk'

    // ebooks
    case 'epub':
    case 'mobi':
      return 'book'

    // text
    case 'txt':
    case 'md':
    case 'rtf':
    case 'log':
    case 'srt':
    case 'vtt':
      return 'text'

    default:
      return 'unknown'
  }
}

export function fileTypeIcon(name: string, mimeType?: string | null): string {
  const k = fileTypeKind(name, mimeType)
  switch (k) {
    case 'word':
      return '📘'
    case 'excel':
      return '📗'
    case 'powerpoint':
      return '📙'
    case 'pdf':
      return '📕'
    case 'image':
      return '🖼️'
    case 'video':
      return '🎞️'
    case 'audio':
      return '🎵'
    case 'archive':
      return '🗜️'
    case 'code':
      return '💻'
    case 'web':
      return '🌐'
    case 'data':
      return '🗄️'
    case 'config':
      return '🧾'
    case 'font':
      return '🔤'
    case 'app':
      return '⚙️'
    case 'disk':
      return '💿'
    case 'book':
      return '📚'
    case 'text':
      return '📄'
    default:
      return '📄'
  }
}
