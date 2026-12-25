import { ref, watch, type Ref } from 'vue'
import { ClientResponseError } from 'pocketbase'

import { pb } from '@/lib/pb'

/** One entry of GET /api/wiki/backlinks (see internal/api/backlinks.go). */
export interface Backlink {
  id: string
  path: string
  title: string
}

// useBacklinks lists the pages that link to the page at `path`, or nothing
// while `path` returns null. The server leaves out pages the reader may not
// see. The list is an extra at the foot of the page, so a failed request
// leaves it empty instead of showing an error.
export function useBacklinks(path: () => string | null): Ref<Backlink[]> {
  const pages = ref<Backlink[]>([])

  watch(
    path,
    async (p) => {
      pages.value = []
      if (p === null) return
      try {
        const res = await pb.send<{ pages: Backlink[] }>('/api/wiki/backlinks', {
          method: 'GET',
          query: { path: p },
          requestKey: 'wiki-backlinks',
        })
        if (p === path()) pages.value = res.pages
      } catch (err) {
        // Going to another page cancels the request; that is not a failure.
        if (!(err instanceof ClientResponseError && err.isAbort)) console.error('backlinks failed', err)
      }
    },
    { immediate: true },
  )

  return pages
}
