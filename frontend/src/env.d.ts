/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<{}, {}, any>
  export default component
}

declare module 'pptx2html' {
  const pptx2html: (content: ArrayBuffer | Uint8Array | any, resultSelector: string, thumbSelector?: string) => Promise<any>
  export default pptx2html
}

declare module 'jquery' {
  const jquery: any
  export default jquery
}

declare module 'd3' {
  const d3: any
  export default d3
}

declare module 'dimple' {
  const dimple: any
  export default dimple
}

declare module 'jszip' {
  const JSZip: any
  export default JSZip
}
