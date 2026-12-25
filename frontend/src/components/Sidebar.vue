<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import { pb } from '@/lib/pb'
import { useAuthStore } from '@/stores/auth'
import { useConfigStore } from '@/stores/config'
import { useDocsStore } from '@/stores/docs'
import { useTheme } from '@/composables/useTheme'
import { useSearch, highlightMatch } from '@/composables/useSearch'
import {
  DropdownMenuRoot,
  DropdownMenuTrigger,
  DropdownMenuPortal,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from 'reka-ui'
import { buildTree, type TreeNode } from './sidebarTree'
import SidebarTreeItem from './SidebarTreeItem.vue'

const emit = defineEmits<{ close: []; collapse: [] }>()

// `open` reflects the drawer state on mobile. When it flips to true the
// sidebar focuses its close button and scrolls the active tree node into
// view — both pieces of context the user expects when they open the drawer.
const props = defineProps<{ open?: boolean }>()

const closeBtn = ref<HTMLButtonElement | null>(null)
const scrollEl = ref<HTMLElement | null>(null)

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    await nextTick()
    closeBtn.value?.focus()
    const active = scrollEl.value?.querySelector<HTMLElement>('[data-active="true"]')
    active?.scrollIntoView({ block: 'center' })
  },
)

const auth = useAuthStore()
const config = useConfigStore()
const docsStore = useDocsStore()
const { list: docs, loading, error } = storeToRefs(docsStore)
const route = useRoute()
const router = useRouter()
const { theme, toggle: toggleTheme } = useTheme()

async function signOut() {
  auth.logout()
  await router.push('/')
}

const avatarUrl = computed(() => {
  const r = auth.record
  if (!r || !r.avatar) return null
  return pb.files.getURL(r, r.avatar)
})

const displayName = computed(() => auth.record?.name || auth.record?.email || '')

onMounted(() => docsStore.load())

const tree = computed<TreeNode[]>(() => buildTree(docs.value))
const hasHome = computed(() => docs.value.some((d) => d.path === ''))

// Fixed links above the page tree: the homepage and the built-in pages that
// are not documents. `icon` is SVG path data, drawn as a 24x24 outline.
const topLinks = computed(() => [
  ...(hasHome.value
    ? [{ to: '/', label: 'Home', icon: 'm3 10 9-7 9 7v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2ZM9 22v-9h6v9' }]
    : []),
  { to: '/recent', label: 'Recent changes', icon: 'M3 12a9 9 0 1 0 18 0a9 9 0 1 0-18 0M12 7v5l3 2' },
])

// ----- Search -----
const q = ref('')
const { isSearching, results, bodyLoading } = useSearch(q, docs)
const docLink = (path: string) => (path === '' ? '/' : `/doc/${path}`)

// Keyboard: focus stays in the search box while the arrow keys move the
// selection through the results, and Enter opens it. The first result starts
// selected, so typing and pressing Enter opens the best match.
const selected = ref(0)
const searchFocused = ref(false)
// Enter was pressed before the content matches for this query arrived.
const openWhenReady = ref(false)
watch(q, () => {
  selected.value = 0
  openWhenReady.value = false
})

function openSelected() {
  const r = results.value[selected.value]
  // While a content search runs, the content matches on screen are still
  // those of the previous query. Title and path matches are always current.
  if (bodyLoading.value && r?.matchType !== 'title-path') {
    openWhenReady.value = true
    return
  }
  openWhenReady.value = false
  if (r) void router.push(docLink(r.path))
}
watch(bodyLoading, (busy) => {
  if (!busy && openWhenReady.value) openSelected()
})

async function onSearchKeydown(e: KeyboardEvent) {
  if (!isSearching.value || e.isComposing) return
  if (e.key === 'Enter') {
    e.preventDefault()
    openSelected()
  } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const next = selected.value + (e.key === 'ArrowDown' ? 1 : -1)
    selected.value = Math.max(0, Math.min(results.value.length - 1, next))
    await nextTick()
    scrollEl.value?.querySelector('[data-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }
}

function onSearchBlur() {
  searchFocused.value = false
  openWhenReady.value = false
}

// ----- Tree expand/collapse -----
const expanded = ref<Set<string>>(new Set())

const currentPath = computed<string | null>(() => {
  if (route.name === 'home') return ''
  if (route.name === 'doc-view') {
    const p = route.params.path
    if (Array.isArray(p)) return p.join('/')
    if (typeof p === 'string') return p
    return ''
  }
  return null
})

watch(
  currentPath,
  (p) => {
    if (p === null) return
    const segments = p.split('/').filter(Boolean)
    let acc = ''
    for (const seg of segments) {
      acc = acc ? `${acc}/${seg}` : seg
      expanded.value.add(acc)
    }
    expanded.value = new Set(expanded.value)
  },
  { immediate: true },
)

// A link in the page body can open a page far down the tree. Scroll the tree
// so that page's row shows. Sets scrollTop by hand: scrollIntoView would also
// move the page behind the sidebar.
function keepActiveInView() {
  const box = scrollEl.value
  const row = box?.querySelector<HTMLElement>('[data-active="true"]')
  if (!box || !row) return
  const b = box.getBoundingClientRect()
  const r = row.getBoundingClientRect()
  if (r.top < b.top || r.bottom > b.bottom) box.scrollTop += r.top - b.top - (b.height - r.height) / 2
}
// After the tree renders: on each navigation, and once the page list loads.
watch([currentPath, docs], () => nextTick(keepActiveInView), { flush: 'post' })

// "/" focuses search, as on most docs sites. Ignored while typing in a field.
const searchInput = ref<HTMLInputElement | null>(null)
function onKeydown(e: KeyboardEvent) {
  if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return
  const t = e.target
  if (t instanceof Element && t.closest('input, textarea, select, [contenteditable="true"]')) return
  e.preventDefault()
  searchInput.value?.focus()
}
onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))

function toggleExpand(path: string) {
  if (expanded.value.has(path)) expanded.value.delete(path)
  else expanded.value.add(path)
  expanded.value = new Set(expanded.value)
}
</script>

<template>
  <div class="flex flex-col h-full">
    <!-- Brand block — stays pinned at the top while the tree scrolls. Top
         padding extends for iOS PWA safe-area so the logo isn't tucked under
         the notch when the drawer covers the whole screen. -->
    <div class="shrink-0 px-4 pb-4 pt-[calc(1rem+env(safe-area-inset-top))] space-y-3">
      <div class="flex items-center justify-between gap-2">
        <RouterLink to="/" class="flex items-center gap-2.5 min-w-0 rounded hover:opacity-80">
          <img src="/logo.svg" alt="" class="shrink-0 w-8 h-8 dark:hidden" />
          <img src="/logo-dark.svg" alt="" class="shrink-0 w-8 h-8 hidden dark:block" />
          <span class="text-base font-semibold leading-tight truncate">
            {{ config.config?.title || 'pb-wiki' }}
          </span>
        </RouterLink>
        <div class="flex items-center gap-1 shrink-0">
          <!-- Theme toggle is duplicated in the mobile top bar, so hide it
               here on mobile to avoid two toggles in the same viewport. -->
          <button
            type="button"
            class="hidden md:block shrink-0 p-1.5 rounded border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            :title="theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'"
            :aria-label="theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'"
            @click="toggleTheme"
          >
            <svg v-if="theme === 'dark'" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="4" />
              <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41" />
            </svg>
            <svg v-else class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
            </svg>
          </button>
          <!-- Collapse — desktop only; App.vue shows the button that brings it back. -->
          <button
            type="button"
            class="hidden md:block shrink-0 p-1.5 rounded border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            title="Hide sidebar"
            aria-label="Hide sidebar"
            @click="emit('collapse')"
          >
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <rect x="3" y="3" width="18" height="18" rx="2" />
              <path d="M9 3v18" />
              <path d="m16 15-3-3 3-3" />
            </svg>
          </button>
          <!-- Close button — only on mobile, when the sidebar is acting as a drawer. -->
          <button
            ref="closeBtn"
            type="button"
            class="md:hidden shrink-0 p-2 rounded border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            aria-label="Close menu"
            @click="emit('close')"
          >
            <svg class="w-5 h-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M18 6 6 18" />
              <path d="m6 6 12 12" />
            </svg>
          </button>
        </div>
      </div>

      <div class="relative">
        <svg
          class="absolute left-2 top-1/2 -translate-y-1/2 w-4 h-4 text-slate-400 pointer-events-none"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
        >
          <circle cx="11" cy="11" r="8" />
          <path d="m21 21-4.3-4.3" />
        </svg>
        <input
          ref="searchInput"
          v-model="q"
          type="search"
          placeholder="Search docs…"
          title="Search (press /)"
          aria-keyshortcuts="/"
          aria-controls="search-results"
          :aria-activedescendant="isSearching && results[selected] ? `search-result-${results[selected].id}` : undefined"
          class="w-full pl-8 pr-2 py-2 md:py-1.5 rounded border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-base md:text-sm focus:outline-none focus:border-primary"
          @keydown="onSearchKeydown"
          @focus="searchFocused = true"
          @blur="onSearchBlur"
        />
      </div>
    </div>

    <!-- Divider -->
    <div class="shrink-0 border-t border-slate-200 dark:border-slate-800" />

    <!-- Tree / search results — the ONLY scrollable region in the sidebar. -->
    <div ref="scrollEl" class="flex-1 min-h-0 overflow-y-auto p-2">
      <!-- Search results — instant title/path matches + debounced body matches -->
      <ul v-if="isSearching" id="search-results" class="space-y-0.5">
        <li v-if="results.length === 0 && !bodyLoading" class="text-sm text-slate-500 px-2 py-1">
          No matches.
        </li>
        <li v-for="(r, i) in results" :key="r.id">
          <RouterLink
            :id="`search-result-${r.id}`"
            :to="docLink(r.path)"
            class="block px-2 py-1.5 rounded hover:bg-slate-100 dark:hover:bg-slate-800"
            :class="{
              'bg-primary/10 text-primary font-medium':
                (r.path === '' && route.path === '/') || route.path === `/doc/${r.path}`,
              'ring-1 ring-inset ring-primary': searchFocused && i === selected,
            }"
            :data-selected="i === selected ? 'true' : null"
          >
            <div class="text-[15px] truncate">{{ r.title || r.path || 'Home' }}</div>
            <div v-if="r.path" class="text-xs text-slate-500 truncate font-mono">{{ r.path }}</div>
            <div
              v-if="r.snippet"
              class="text-xs text-slate-600 dark:text-slate-400 mt-0.5 line-clamp-2"
              v-html="highlightMatch(r.snippet)"
            />
          </RouterLink>
        </li>
        <li v-if="bodyLoading" class="text-xs text-slate-500 px-2 py-1.5 italic">
          Searching content…
        </li>
      </ul>

      <!-- Tree -->
      <template v-else>
        <!-- Same row shape as SidebarTreeItem, with the icon where the tree
             has its chevron, so these labels line up with the page titles. -->
        <ul class="space-y-0.5">
          <li v-for="link in topLinks" :key="link.to">
            <RouterLink
              :to="link.to"
              class="flex items-center pl-1 rounded text-[15px] hover:bg-slate-100 dark:hover:bg-slate-800"
              :class="{ 'bg-primary/10 text-primary font-medium': route.path === link.to }"
              :data-active="route.path === link.to ? 'true' : null"
            >
              <span class="shrink-0 w-9 h-9 flex items-center justify-center" aria-hidden="true">
                <svg
                  class="w-4 h-4"
                  :class="{ 'text-slate-500': route.path !== link.to }"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <path :d="link.icon" />
                </svg>
              </span>
              <span class="flex-1 min-w-0 py-2 pr-2 truncate">{{ link.label }}</span>
            </RouterLink>
          </li>
        </ul>

        <div class="flex items-center justify-between mt-4 mb-1 px-2">
          <h2 class="text-xs uppercase tracking-wide text-slate-500">Pages</h2>
          <RouterLink
            v-if="auth.isEditor"
            to="/new/"
            class="text-xs text-slate-500 hover:underline"
            title="Create a new top-level page"
          >
            + New
          </RouterLink>
        </div>

        <ul v-if="!loading && tree.length > 0" class="space-y-0.5">
          <SidebarTreeItem
            v-for="node in tree"
            :key="node.fullPath"
            :node="node"
            :depth="0"
            :expanded="expanded"
            :on-toggle="toggleExpand"
          />
        </ul>
        <p v-else-if="loading" class="text-sm text-slate-500 px-2 py-1">Loading…</p>
        <p v-else-if="error" class="text-sm text-red-600 dark:text-red-400 px-2 py-1">
          {{ error instanceof Error ? error.message : String(error) }}
        </p>
        <p v-else class="text-sm text-slate-500 px-2 py-1">No pages yet.</p>
      </template>
    </div>

    <!-- User menu — pinned to bottom. Bottom padding extends for iOS PWA
         safe-area so the menu trigger isn't crowded against the home
         indicator. Theme toggle lives in the brand block at the top. -->
    <div class="shrink-0 border-t border-slate-200 dark:border-slate-800 px-3 pt-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))]">
      <template v-if="auth.isAuthenticated">
        <DropdownMenuRoot>
          <DropdownMenuTrigger
            as="button"
            type="button"
            class="flex items-center gap-2 w-full p-1 -m-1 rounded hover:bg-slate-100 dark:hover:bg-slate-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            :aria-label="`Account menu for ${auth.record?.email}`"
            >
              <div class="w-8 h-8 rounded-full bg-primary text-white text-sm font-medium flex items-center justify-center shrink-0 overflow-hidden">
                <img
                  v-if="avatarUrl"
                  :src="avatarUrl"
                  :alt="displayName"
                  class="w-full h-full object-cover"
                />
                <span v-else>{{ (auth.record?.email ?? '?').charAt(0).toUpperCase() }}</span>
              </div>
              <div class="min-w-0 flex-1 text-left">
                <div class="text-sm truncate">{{ displayName }}</div>
                <div class="text-xs text-slate-500">{{ auth.role }}</div>
              </div>
              <svg class="w-3.5 h-3.5 text-slate-400 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="m6 9 6 6 6-6" />
              </svg>
            </DropdownMenuTrigger>
            <DropdownMenuPortal>
              <DropdownMenuContent
                side="top"
                align="start"
                :side-offset="6"
                class="min-w-[12rem] rounded-lg border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-1 shadow-md text-sm focus:outline-none z-[60]"
              >
                <DropdownMenuItem as-child>
                  <RouterLink
                    to="/account"
                    class="flex items-center gap-2 px-2 py-1.5 rounded cursor-pointer outline-none data-[highlighted]:bg-slate-100 dark:data-[highlighted]:bg-slate-800"
                  >
                    <svg class="w-4 h-4 text-slate-500" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                      <path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2" />
                      <circle cx="12" cy="7" r="4" />
                    </svg>
                    Account
                  </RouterLink>
                </DropdownMenuItem>
                <DropdownMenuItem
                  v-if="auth.isAdmin"
                  as-child
                >
                  <RouterLink
                    to="/admin"
                    class="flex items-center gap-2 px-2 py-1.5 rounded cursor-pointer outline-none data-[highlighted]:bg-slate-100 dark:data-[highlighted]:bg-slate-800"
                  >
                    <svg class="w-4 h-4 text-slate-500" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                      <circle cx="12" cy="12" r="3" />
                      <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
                    </svg>
                    Admin
                  </RouterLink>
                </DropdownMenuItem>
                <DropdownMenuSeparator
                  class="h-px my-1 bg-slate-200 dark:bg-slate-800"
                />
                <DropdownMenuItem
                  class="flex items-center gap-2 px-2 py-1.5 rounded cursor-pointer outline-none data-[highlighted]:bg-slate-100 dark:data-[highlighted]:bg-slate-800 text-red-600 dark:text-red-400"
                  @select="signOut"
                >
                  <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                    <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
                    <polyline points="16 17 21 12 16 7" />
                    <line x1="21" y1="12" x2="9" y2="12" />
                  </svg>
                  Sign out
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenuPortal>
        </DropdownMenuRoot>
      </template>
      <template v-else>
        <RouterLink
          to="/login"
          class="block text-center rounded-lg bg-primary hover:bg-primary-hover text-white text-sm font-medium px-3 py-1.5"
        >
          Sign in
        </RouterLink>
      </template>
    </div>
  </div>
</template>
