<script setup lang="ts">
// Original line icons on a 24 by 24 grid. Decorative: the control or text
// beside an icon carries its name.
const paths = {
  globe: 'M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18M3 12h18M12 3c-5 5-5 13 0 18M12 3c5 5 5 13 0 18',
  theme: 'M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18M12 3v18M12 7l5 0M12 12h9M12 17h5',
  menu: 'M4 6h16M4 12h16M4 18h16',
  more: 'M5 11.5a.5.5 0 1 0 0 1a.5.5 0 1 0 0-1M12 11.5a.5.5 0 1 0 0 1a.5.5 0 1 0 0-1M19 11.5a.5.5 0 1 0 0 1a.5.5 0 1 0 0-1',
  close: 'M5 5l14 14M19 5L5 19',
  account: 'M12 4a4 4 0 1 0 0 8a4 4 0 1 0 0-8M4 21c0-4 3-6 8-6s8 2 8 6',
  edit: 'M4 20l1-5L16 4l4 4L9 19zM13 7l4 4',
  plus: 'M12 5v14M5 12h14',
  check: 'M4 13l5 5L20 6',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
  arrow: 'M4 12h16M14 6l6 6-6 6',
  chevron: 'M9 5l7 7-7 7',
  bold: 'M7 4v16M7 4h6a4 4 0 0 1 0 8H7M7 12h7a4 4 0 0 1 0 8H7',
  italic: 'M10 4h8M6 20h8M14 4l-4 16',
  strike: 'M4 12h16M17 7c-1-4-10-4-10 1 0 2 2 3 5 4M7 17c1 4 10 4 10-1 0-1 0-2-1-3',
  code: 'M8 7l-5 5 5 5M16 7l5 5-5 5',
  link: 'M10 14a4 4 0 0 0 6 0l4-4a4 4 0 0 0-6-6l-1 1M14 10a4 4 0 0 0-6 0l-4 4a4 4 0 0 0 6 6l1-1',
  bullets: 'M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01',
  numbers: 'M10 6h10M10 12h10M10 18h10M4 4l1-1v6M3 14c0-2 3-2 3 0 0 1-3 2-3 4h3',
  tasks: 'M3 6l2 2 3-4M12 6h8M3 16l2 2 3-4M12 16h8',
  indent: 'M4 5h16M12 12h8M4 19h16M4 9l3 3-3 3',
  outdent: 'M4 5h16M12 12h8M4 19h16M7 9l-3 3 3 3',
  quote: 'M5 5v14M10 8h10M10 12h10M10 16h6',
  rule: 'M3 12h18M7 5h10M7 19h10',
  undo: 'M4 9h10a5 5 0 0 1 0 10H8M8 5L4 9l4 4',
  redo: 'M20 9H10a5 5 0 0 0 0 10h6M16 5l4 4-4 4',
  picture: 'M4 5h16v14H4zM4 16l5-5 4 4 3-3 4 4M15 8.5a.5.5 0 1 0 0 1a.5.5 0 1 0 0-1',
  table: 'M4 5h16v14H4zM4 10h16M4 14.5h16M12 5v14',
  rows: 'M4 4h16v6H4zM4 14h16v6H4z',
  columns: 'M4 4h6v16H4zM14 4h6v16h-6z',
  cells: 'M4 5h16v14H4zM12 5v3M12 16v3M7 12h10M9 10l-2 2 2 2M15 10l2 2-2 2',
  bell: 'M6 10a6 6 0 0 1 12 0c0 5 2 6 2 7H4c0-1 2-2 2-7M10 20h4',
  search: 'M10 4a6 6 0 1 0 0 12a6 6 0 1 0 0-12M15 15l5 5',
}
export type IconName = keyof typeof paths
// These point along the line of text, so they turn around in Hebrew.
const mirrored = new Set<IconName>(['arrow', 'chevron', 'bullets', 'tasks', 'indent', 'outdent', 'quote', 'undo', 'redo'])
defineProps<{ name: IconName }>()
</script>

<template>
  <svg :class="{ 'rtl:-scale-x-100': mirrored.has(name) }" viewBox="0 0 24 24" class="size-5 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path :d="paths[name]" />
  </svg>
</template>
