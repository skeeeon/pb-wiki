<script setup lang="ts">
import { computed, ref, watch, toRef, onMounted, onUnmounted } from 'vue'
import { useRouter, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { MdEditor } from 'md-editor-v3'
import 'md-editor-v3/lib/style.css'
import {
  AlertDialogRoot,
  AlertDialogTrigger,
  AlertDialogPortal,
  AlertDialogOverlay,
  AlertDialogContent,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogCancel,
  AlertDialogAction,
} from 'reka-ui'

import { pb } from '@/lib/pb'
import { groupIds, groupNames } from '@/lib/groups'
import type { AccessLevel } from '@/lib/types'
import { useDoc } from '@/composables/useDoc'
import { useAuthStore } from '@/stores/auth'
import { useDocsStore } from '@/stores/docs'
import { useTheme } from '@/composables/useTheme'

const props = defineProps<{ path: string; mode: 'edit' | 'new' }>()
const path = toRef(props, 'path')
const router = useRouter()
const auth = useAuthStore()
const docsStore = useDocsStore()
const { theme } = useTheme()

// In 'new' mode we never fetch — passing a sentinel path that won't exist so
// the composable's 404 branch fires and we stay in a blank-form state.
const fetchPath = () => (props.mode === 'edit' ? path.value : '\x00__pb-wiki-new__')
const { doc, loading } = useDoc(fetchPath)

const title = ref('')
const body = ref('')
// '' = let the server copy the parent page's access (new pages only).
const access = ref<AccessLevel | ''>('')
const groupsText = ref('')
const navOrder = ref(0)
const newPath = ref(path.value)
const saving = ref(false)
const deleting = ref(false)
const errorMsg = ref('')
const savedState = ref('')
const savedInPlace = ref(false)

// Cancel target — edit mode goes back to the saved doc, new mode pops up
// to the parent path (or home if it was already top-level).
const cancelTo = computed(() => {
  if (props.mode === 'edit') return `/doc/${path.value}`
  const parent = path.value.replace(/\/?[^/]*$/, '')
  return parent ? `/doc/${parent}` : '/'
})

// Re-hydrate the form when the underlying doc resolves (edit mode) or the
// route path changes (e.g. clicking another doc's Edit link).
watch(
  [doc, path],
  ([d, p]) => {
    if (props.mode === 'edit') {
      title.value = d?.title ?? ''
      body.value = d?.body ?? ''
      newPath.value = d?.path ?? p
      access.value = d?.access ?? 'public'
      groupsText.value = groupNames(d?.expand?.groups)
      navOrder.value = d?.nav_order ?? 0
    } else {
      title.value = ''
      body.value = ''
      newPath.value = p
      access.value = ''
      groupsText.value = ''
      navOrder.value = 0
    }
    savedState.value = formState()
    savedInPlace.value = false
  },
  { immediate: true },
)

// Unsaved edits: the form differs from what was loaded (or from blank, for a
// new page). Line endings are ignored: the editor turns \r\n into \n, which
// would make a page imported with Windows line endings look edited.
function formState() {
  const text = body.value.replace(/\r\n/g, '\n')
  return JSON.stringify([newPath.value, title.value, text, access.value, groupsText.value, navOrder.value])
}
const dirty = computed(() => formState() !== savedState.value)

function confirmLeave() {
  if (dirty.value && !window.confirm('Leave without saving? Your changes will be lost.')) return false
}
onBeforeRouteLeave(confirmLeave)
onBeforeRouteUpdate(confirmLeave)

// Closing or reloading the tab. Browsers show their own message.
function onBeforeUnload(e: BeforeUnloadEvent) {
  if (dirty.value) e.preventDefault()
}
onMounted(() => window.addEventListener('beforeunload', onBeforeUnload))
onUnmounted(() => window.removeEventListener('beforeunload', onBeforeUnload))

// Ctrl+S / Cmd+S anywhere on the page. With the cursor in the editor,
// md-editor-v3 handles the key itself (@on-save) and prevents the default.
function onKeydown(e: KeyboardEvent) {
  if (e.defaultPrevented || !(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey) return
  if (e.key.toLowerCase() !== 's') return
  e.preventDefault()
  void save(true)
}
onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))

// The editor's fullscreen mode stops the page behind it from scrolling, and
// does not undo that when it unmounts, as after a save that opens the page.
onUnmounted(() => {
  document.body.style.overflow = ''
})

// md-editor-v3 calls this with the dropped/pasted files and expects either a
// promise-resolved string[] or invocation of callBack(string[]) with absolute
// asset URLs. We POST each file to the `assets` collection and return PB's
// auto-generated download URL.
async function onUploadImg(files: File[], callBack: (urls: string[]) => void) {
  try {
    const urls: string[] = []
    for (const file of files) {
      const fd = new FormData()
      fd.append('file', file)
      if (auth.record?.id) fd.append('uploaded_by', auth.record.id)
      const rec = await pb.collection('assets').create(fd)
      urls.push(pb.files.getURL(rec, rec.file))
    }
    callBack(urls)
  } catch (err) {
    errorMsg.value = `Upload failed: ${err instanceof Error ? err.message : String(err)}`
  }
}

// The Save button saves and opens the page. Ctrl+S and the editor's own save
// button (`stay`) save and keep the editor open. A new or renamed page has a
// new address, so there `stay` opens the page like the Save button does.
async function save(stay = false) {
  if (saving.value || (props.mode === 'edit' && loading.value)) return
  // Nothing changed: a save would only add an empty revision to the history.
  if (props.mode === 'edit' && !dirty.value) {
    if (stay) savedInPlace.value = true
    else router.push(cancelTo.value)
    return
  }
  saving.value = true
  errorMsg.value = ''
  const sent = formState()
  try {
    const data: Record<string, unknown> = {
      path: newPath.value.trim().replace(/^\/+|\/+$/g, ''),
      title: title.value,
      body: body.value,
      updated_by: auth.record?.id,
      nav_order: navOrder.value,
    }
    if (access.value) {
      data.access = access.value
      data.groups = access.value === 'restricted' ? await groupIds(groupsText.value) : []
    }
    const inPlace = stay && props.mode === 'edit' && !!doc.value && data.path === path.value
    if (props.mode === 'edit' && doc.value) {
      await pb.collection('documents').update(doc.value.id, data)
    } else {
      await pb.collection('documents').create(data)
    }
    await docsStore.reload()
    if (inPlace) {
      // What was sent, not what the form holds now: text typed while the
      // save ran is still unsaved.
      savedState.value = sent
      savedInPlace.value = true
      return
    }
    savedState.value = formState()
    router.push(`/doc/${data.path}`)
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}

async function deleteDoc() {
  if (!doc.value || deleting.value) return
  deleting.value = true
  try {
    await pb.collection('documents').delete(doc.value.id)
    await docsStore.reload()
    savedState.value = formState() // the page is gone; nothing to warn about
    router.push('/')
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : String(err)
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <div class="max-w-6xl mx-auto space-y-4">
    <header class="flex items-baseline justify-between gap-4 flex-wrap">
      <h1 class="text-lg font-semibold">
        {{ mode === 'edit' ? 'Edit' : 'New' }} document
      </h1>
      <nav class="flex items-center gap-2 text-sm">
        <span role="status" class="text-slate-500">{{ savedInPlace && !dirty ? 'Saved' : '' }}</span>
        <RouterLink
          :to="cancelTo"
          class="inline-flex items-center px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
        >
          Cancel
        </RouterLink>
        <button
          type="button"
          :disabled="saving || (mode === 'edit' && loading)"
          class="rounded-lg bg-primary hover:bg-primary-hover text-white px-3 py-1.5 font-medium disabled:opacity-60"
          :title="mode === 'edit' ? 'Save and open the page. Ctrl+S saves and keeps editing.' : undefined"
          @click="save()"
        >
          {{ saving ? 'Saving…' : 'Save' }}
        </button>
      </nav>
    </header>

    <div class="grid gap-3 sm:grid-cols-[1fr_2fr]">
      <label class="block text-sm">
        <span class="text-slate-700 dark:text-slate-300">Path</span>
        <input
          v-model="newPath"
          class="mt-1 block w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-sm font-mono"
          placeholder="engineering/runbooks/deploy"
        />
      </label>
      <label class="block text-sm">
        <span class="text-slate-700 dark:text-slate-300">Title</span>
        <input
          v-model="title"
          class="mt-1 block w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-sm"
        />
      </label>
      <label class="block text-sm">
        <span class="text-slate-700 dark:text-slate-300">Sidebar position</span>
        <input
          v-model.number="navOrder"
          type="number"
          step="1"
          title="Siblings sort by this number, then by name"
          class="mt-1 block w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-sm"
        />
      </label>
      <label class="block text-sm">
        <span class="text-slate-700 dark:text-slate-300">Access</span>
        <select
          v-model="access"
          class="mt-1 block w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-sm"
        >
          <option v-if="mode === 'new'" value="">Same as parent page</option>
          <option value="public">Public: anyone</option>
          <option value="private">Private: logged-in users</option>
          <option value="restricted">Restricted: members of groups</option>
        </select>
      </label>
      <label v-if="access === 'restricted'" class="block text-sm">
        <span class="text-slate-700 dark:text-slate-300">Groups</span>
        <input
          v-model="groupsText"
          placeholder="comma, separated, groups"
          class="mt-1 block w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-sm font-mono"
        />
      </label>
    </div>

    <MdEditor
      v-model="body"
      language="en-US"
      :theme="theme"
      :on-upload-img="onUploadImg"
      no-echarts
      @on-save="save(true)"
      :style="{ height: 'calc(100dvh - 16rem)' }"
    />

    <p v-if="errorMsg" class="text-sm text-red-600 dark:text-red-400">
      {{ errorMsg }}
    </p>

    <!-- Danger zone — only shown when editing an existing doc. Kept far from
         the primary Save/Cancel actions so it's never a mis-click. -->
    <section
      v-if="mode === 'edit' && doc"
      class="mt-8 rounded-lg border border-red-200 dark:border-red-900/50 p-4"
    >
      <div class="flex items-start justify-between gap-4 flex-wrap">
        <div class="min-w-0">
          <h2 class="text-sm font-semibold text-red-700 dark:text-red-400">Danger zone</h2>
          <p class="text-xs text-slate-600 dark:text-slate-400 mt-1">
            An admin can restore a deleted page under Admin → Deleted. Pages under
            <code class="font-mono">{{ doc.path || '/' }}</code> are not deleted with it.
          </p>
        </div>
        <AlertDialogRoot>
          <AlertDialogTrigger
            as="button"
            type="button"
            class="shrink-0 inline-flex items-center gap-1.5 rounded-lg border border-red-300 dark:border-red-900/70 text-red-700 dark:text-red-400 px-3 py-1.5 text-sm font-medium hover:bg-red-50 dark:hover:bg-red-950/30"
          >
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="3 6 5 6 21 6" />
              <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
              <path d="M10 11v6M14 11v6" />
              <path d="M9 6V4a2 2 0 0 1 2-2h2a2 2 0 0 1 2 2v2" />
            </svg>
            Delete this page
          </AlertDialogTrigger>
          <AlertDialogPortal>
            <AlertDialogOverlay class="fixed inset-0 z-[80] bg-black/50 data-[state=open]:animate-in data-[state=open]:fade-in" />
            <AlertDialogContent
              class="fixed left-1/2 top-1/2 z-[81] w-[min(90vw,28rem)] -translate-x-1/2 -translate-y-1/2 rounded-lg border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-xl focus:outline-none"
            >
              <AlertDialogTitle class="text-base font-semibold">
                Delete this page?
              </AlertDialogTitle>
              <AlertDialogDescription class="mt-2 text-sm text-slate-600 dark:text-slate-400">
                <span class="font-medium text-slate-900 dark:text-slate-100">
                  {{ doc.title || doc.path || 'Untitled' }}
                </span>
                will be removed. An admin can restore it under Admin → Deleted.
              </AlertDialogDescription>
              <div class="mt-5 flex justify-end gap-2">
                <AlertDialogCancel
                  as="button"
                  type="button"
                  class="inline-flex items-center rounded-lg border border-slate-300 dark:border-slate-700 px-3 py-1.5 text-sm hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  Cancel
                </AlertDialogCancel>
                <AlertDialogAction
                  as="button"
                  type="button"
                  :disabled="deleting"
                  class="inline-flex items-center rounded-lg bg-red-600 hover:bg-red-700 text-white px-3 py-1.5 text-sm font-medium disabled:opacity-60"
                  @click="deleteDoc"
                >
                  {{ deleting ? 'Deleting…' : 'Delete' }}
                </AlertDialogAction>
              </div>
            </AlertDialogContent>
          </AlertDialogPortal>
        </AlertDialogRoot>
      </div>
    </section>
  </div>
</template>
