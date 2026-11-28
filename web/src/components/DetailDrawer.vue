<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

// docked: on wide screens the panel sits beside the content, non-modal --
// no backdrop, no focus trap, the list behind it stays usable.
const props = defineProps<{ open: boolean; title: string; back?: string; docked?: boolean }>()
const emit = defineEmits<{ close: []; back: [] }>()

const drawer = ref<HTMLElement | null>(null)
const closeButton = ref<HTMLButtonElement | null>(null)
const backButton = ref<HTMLButtonElement | null>(null)
// Where focus was when the drawer opened -- put back on close so keyboard
// users land on the card they activated, not at the top of the page.
let returnFocusTo: HTMLElement | null = null

// A docked panel opened from a table row or a card leaves focus there, so the
// arrow keys keep moving through the list and the panel follows (see ListTable
// and useCardNav).
const keepFocusInTable = () => !!props.docked && !!document.activeElement?.closest('.lt, .card--clickable, .prot .row')

watch(
  () => props.open,
  async (open) => {
    if (open) {
      returnFocusTo = document.activeElement as HTMLElement | null
      await nextTick()
      if (!keepFocusInTable()) closeButton.value?.focus()
    } else if (returnFocusTo && document.contains(returnFocusTo)) {
      // Only when focus is lost or inside the panel: if the arrow keys moved it
      // to another card or row meanwhile, it stays where the user is.
      const a = document.activeElement
      if (!a || a === document.body || drawer.value?.contains(a)) returnFocusTo.focus()
      returnFocusTo = null
    }
  },
)

// Drilling from one view into another (stack -> container) replaces the
// content the user just activated, which would drop focus to <body>; put it
// on the back link if there is one, otherwise on the close button.
watch(
  () => props.title,
  async () => {
    if (!props.open || keepFocusInTable()) return
    await nextTick()
    ;(backButton.value ?? closeButton.value)?.focus()
  },
)

const FOCUSABLE = 'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])'

// Escape closes; Tab is trapped inside the drawer while it is open (it is
// aria-modal, so the page behind must not be reachable).
function onKeydown(e: KeyboardEvent) {
  if (!props.open) return
  if (e.key === 'Escape') {
    emit('close')
    return
  }
  if (e.key !== 'Tab' || !drawer.value || props.docked) return
  const items = [...drawer.value.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => !el.hasAttribute('disabled'))
  if (items.length === 0) return
  const first = items[0]
  const last = items[items.length - 1]
  if (e.shiftKey && document.activeElement === first) {
    e.preventDefault()
    last.focus()
  } else if (!e.shiftKey && document.activeElement === last) {
    e.preventDefault()
    first.focus()
  } else if (!drawer.value.contains(document.activeElement)) {
    e.preventDefault()
    first.focus()
  }
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => document.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div v-if="!docked" class="drawer-backdrop" :class="{ open }" aria-hidden="true" @click="emit('close')" />
  <div
    ref="drawer"
    class="drawer"
    :class="{ open, 'drawer--docked': docked }"
    role="dialog"
    :aria-modal="docked ? 'false' : 'true'"
    aria-labelledby="drawer-title"
    :inert="!open"
  >
    <div class="drawer__header">
      <div class="drawer__titlebox">
        <button v-if="back" ref="backButton" class="drawer__back" @click="emit('back')">&lsaquo; {{ back }}</button>
        <span id="drawer-title" class="drawer__title"><slot name="title-icon" />{{ title }}</span>
      </div>
      <button ref="closeButton" class="drawer__close" aria-label="Close" @click="emit('close')">&times;</button>
    </div>
    <!-- focusable so keyboard users can scroll it when its content has nothing else to tab to -->
    <div class="drawer__body" tabindex="0" role="region" aria-labelledby="drawer-title">
      <slot />
    </div>
  </div>
</template>
