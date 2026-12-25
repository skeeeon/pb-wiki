<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'

import { pb } from '@/lib/pb'
import { relativeTime } from '@/lib/time'
import { useDocsStore } from '@/stores/docs'
import AdminNav from '@/components/admin/AdminNav.vue'

/** One entry of GET /api/wiki/deleted (see internal/api/deleted.go). */
interface DeletedPage {
  id: string
  path: string
  title: string
  deleted: string
  deleted_by: string
  path_taken: boolean
}

const docsStore = useDocsStore()

const pages = ref<DeletedPage[]>([])
const loading = ref(true)
const errorMsg = ref('')
const restoring = ref<string | null>(null) // id of the page being restored
const restored = ref<{ path: string; title: string } | null>(null)

async function load() {
  try {
    const res = await pb.send<{ pages: DeletedPage[] }>('/api/wiki/deleted', { method: 'GET' })
    pages.value = res.pages
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}
onMounted(load)

async function restore(p: DeletedPage) {
  if (restoring.value) return
  restoring.value = p.id
  errorMsg.value = ''
  restored.value = null
  try {
    await pb.send(`/api/wiki/deleted/${p.id}/restore`, { method: 'POST' })
    restored.value = { path: p.path, title: p.title || p.path || 'Home' }
    await docsStore.reload()
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : String(err)
  } finally {
    restoring.value = null
  }
  // Also after a failure: the page or its path may have changed meanwhile.
  await load()
}
</script>

<template>
  <div class="max-w-5xl mx-auto space-y-6">
    <AdminNav />

    <header>
      <h1 class="text-xl font-semibold">Deleted pages</h1>
      <p class="text-sm text-slate-500">
        Restoring a page brings back its text, access, history and images. Deleted pages stay here
        for as long as the audit log keeps them, one year by default.
      </p>
    </header>

    <p v-if="errorMsg" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ errorMsg }}</p>
    <p v-if="restored" role="status" class="text-sm text-green-600 dark:text-green-400">
      Restored
      <RouterLink :to="restored.path === '' ? '/' : `/doc/${restored.path}`" class="underline">{{
        restored.title
      }}</RouterLink>.
    </p>

    <p v-if="loading" class="text-sm text-slate-500">Loading…</p>
    <p v-else-if="pages.length === 0 && !errorMsg" class="text-sm text-slate-500">No deleted pages.</p>

    <ul
      v-else-if="pages.length > 0"
      class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-sm divide-y divide-slate-200 dark:divide-slate-800"
    >
      <li v-for="p in pages" :key="p.id" class="flex items-center justify-between gap-4 px-4 sm:px-6 py-3">
        <div class="min-w-0">
          <div class="truncate">{{ p.title || p.path || 'Home' }}</div>
          <div class="text-xs text-slate-500 truncate font-mono">{{ p.path || '(homepage)' }}</div>
          <div class="text-xs text-slate-500 mt-0.5">
            Deleted <time :title="new Date(p.deleted).toLocaleString()">{{ relativeTime(p.deleted) }}</time>
            <template v-if="p.deleted_by"> by {{ p.deleted_by }}</template>
          </div>
          <div v-if="p.path_taken" class="text-xs mt-0.5">
            Another page now uses this path. Move or rename that page to restore this one.
          </div>
        </div>
        <button
          type="button"
          :disabled="p.path_taken || restoring !== null"
          :aria-label="`Restore ${p.title || p.path || 'Home'}`"
          class="shrink-0 rounded-lg border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 px-3 py-1.5 text-sm font-medium disabled:opacity-50 disabled:cursor-not-allowed"
          @click="restore(p)"
        >
          {{ restoring === p.id ? 'Restoring…' : 'Restore' }}
        </button>
      </li>
    </ul>
  </div>
</template>
