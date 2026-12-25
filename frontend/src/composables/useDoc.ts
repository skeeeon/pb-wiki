import { ref, watchEffect, type Ref } from 'vue'

import { setPageContent } from '@/lib/pageContent'
import { pb } from '@/lib/pb'
import type { DocumentRecord } from '@/lib/types'

// useDoc fetches the document at the given path. The path is reactive: when
// it changes, the doc is refetched. Returns refs that mirror the four states:
//   loading      — request in flight
//   notFound     — server returned 404 (no doc at that path yet)
//   error        — any other failure
//   doc          — the record on success
export function useDoc(path: () => string): {
  doc: Ref<DocumentRecord | null>
  loading: Ref<boolean>
  notFound: Ref<boolean>
  error: Ref<unknown>
  reload: () => Promise<void>
} {
  const doc = ref<DocumentRecord | null>(null)
  const loading = ref(false)
  const notFound = ref(false)
  const error = ref<unknown>(null)

  // Only the newest fetch may change the state. Going back twice in a row on a
  // slow connection starts two, and the first may finish last.
  let latest = 0

  async function fetchAt(p: string) {
    const n = ++latest
    loading.value = true
    notFound.value = false
    error.value = null
    try {
      const found = await pb
        .collection('documents')
        .getFirstListItem<DocumentRecord>(pb.filter('path = {:path}', { path: p }), {
          expand: 'updated_by,groups',
        })
      if (n === latest) doc.value = found
    } catch (err: unknown) {
      if (n !== latest) return
      if (isClientError(err) && err.status === 404) {
        notFound.value = true
        doc.value = null
      } else {
        error.value = err
        doc.value = null
      }
    } finally {
      if (n === latest) loading.value = false
    }
  }

  watchEffect(() => {
    setPageContent(fetchAt(path()))
  })

  return {
    doc,
    loading,
    notFound,
    error,
    reload: () => fetchAt(path()),
  }
}

function isClientError(err: unknown): err is { status: number } {
  return typeof err === 'object' && err !== null && 'status' in err
}
