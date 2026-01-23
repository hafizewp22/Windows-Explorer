<script setup lang="ts">
import { computed } from 'vue'
import { fileTypeKind, type FileKind } from '../fileTypeIcon'

const props = withDefaults(
  defineProps<{
    name: string
    mimeType?: string | null
    size?: number
  }>(),
  {
    mimeType: null,
    size: 18
  }
)

const kind = computed<FileKind>(() => fileTypeKind(props.name, props.mimeType))

const meta = computed(() => {
  const k = kind.value
  switch (k) {
    case 'word':
      return { label: 'Word document', text: 'W' }
    case 'excel':
      return { label: 'Excel spreadsheet', text: 'X' }
    case 'powerpoint':
      return { label: 'PowerPoint presentation', text: 'P' }
    case 'pdf':
      return { label: 'PDF document', text: 'PDF' }
    case 'image':
      return { label: 'Image', text: 'IMG' }
    case 'video':
      return { label: 'Video', text: 'VID' }
    case 'audio':
      return { label: 'Audio', text: 'AUD' }
    case 'archive':
      return { label: 'Archive', text: 'ZIP' }
    case 'code':
      return { label: 'Code file', text: '{ }' }
    case 'web':
      return { label: 'Web file', text: '<>' }
    case 'data':
      return { label: 'Data file', text: 'DATA' }
    case 'config':
      return { label: 'Config file', text: 'CFG' }
    case 'font':
      return { label: 'Font', text: 'Aa' }
    case 'app':
      return { label: 'Application', text: 'APP' }
    case 'disk':
      return { label: 'Disk image', text: 'ISO' }
    case 'book':
      return { label: 'eBook', text: 'BK' }
    case 'text':
      return { label: 'Text file', text: 'TXT' }
    default:
      return { label: 'File', text: 'FILE' }
  }
})

const style = computed(() => ({
  width: `${props.size}px`,
  height: `${props.size}px`,
  fontSize: `${Math.max(9, Math.floor(props.size * 0.52))}px`
}))
</script>

<template>
  <span class="fi" :class="`fi--${kind}`" :style="style" :title="meta.label" aria-hidden="true">
    <span class="fiText">{{ meta.text }}</span>
  </span>
</template>

<style scoped>
.fi {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 6px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(255, 255, 255, 0.04);
  color: white;
  box-sizing: border-box;
  line-height: 1;
  flex: 0 0 auto;
}

.fiText {
  font-weight: 800;
  letter-spacing: 0.2px;
  transform: translateY(0.5px);
  user-select: none;
}

/* Windows-ish accent colors */
.fi--word {
  background: linear-gradient(180deg, rgba(43, 87, 154, 0.95), rgba(43, 87, 154, 0.78));
  border-color: rgba(43, 87, 154, 0.85);
}

.fi--excel {
  background: linear-gradient(180deg, rgba(33, 115, 70, 0.95), rgba(33, 115, 70, 0.78));
  border-color: rgba(33, 115, 70, 0.85);
}

.fi--powerpoint {
  background: linear-gradient(180deg, rgba(210, 71, 38, 0.95), rgba(210, 71, 38, 0.78));
  border-color: rgba(210, 71, 38, 0.85);
}

.fi--pdf {
  background: linear-gradient(180deg, rgba(185, 28, 28, 0.95), rgba(185, 28, 28, 0.78));
  border-color: rgba(185, 28, 28, 0.85);
}

.fi--image {
  background: linear-gradient(180deg, rgba(109, 40, 217, 0.95), rgba(109, 40, 217, 0.78));
  border-color: rgba(109, 40, 217, 0.85);
}

.fi--video {
  background: linear-gradient(180deg, rgba(14, 165, 233, 0.95), rgba(14, 165, 233, 0.78));
  border-color: rgba(14, 165, 233, 0.85);
}

.fi--audio {
  background: linear-gradient(180deg, rgba(219, 39, 119, 0.95), rgba(219, 39, 119, 0.78));
  border-color: rgba(219, 39, 119, 0.85);
}

.fi--archive {
  background: linear-gradient(180deg, rgba(161, 98, 7, 0.95), rgba(161, 98, 7, 0.78));
  border-color: rgba(161, 98, 7, 0.85);
}

.fi--code {
  background: linear-gradient(180deg, rgba(100, 116, 139, 0.95), rgba(100, 116, 139, 0.78));
  border-color: rgba(100, 116, 139, 0.85);
}

.fi--web {
  background: linear-gradient(180deg, rgba(2, 132, 199, 0.95), rgba(2, 132, 199, 0.78));
  border-color: rgba(2, 132, 199, 0.85);
}

.fi--data,
.fi--config {
  background: linear-gradient(180deg, rgba(71, 85, 105, 0.95), rgba(71, 85, 105, 0.78));
  border-color: rgba(71, 85, 105, 0.85);
}

.fi--font {
  background: linear-gradient(180deg, rgba(124, 58, 237, 0.95), rgba(124, 58, 237, 0.78));
  border-color: rgba(124, 58, 237, 0.85);
}

.fi--app,
.fi--disk {
  background: linear-gradient(180deg, rgba(55, 65, 81, 0.95), rgba(55, 65, 81, 0.78));
  border-color: rgba(55, 65, 81, 0.85);
}

.fi--book {
  background: linear-gradient(180deg, rgba(127, 29, 29, 0.95), rgba(127, 29, 29, 0.78));
  border-color: rgba(127, 29, 29, 0.85);
}

.fi--text,
.fi--unknown {
  background: linear-gradient(180deg, rgba(51, 65, 85, 0.95), rgba(51, 65, 85, 0.78));
  border-color: rgba(51, 65, 85, 0.85);
}
</style>
