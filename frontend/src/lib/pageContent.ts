import { nextTick } from 'vue'

// The fetch that fills the open page. Going back restores the scroll position
// (scrollBehavior in router/index.ts), and that has to wait for the content:
// before it arrives the page is too short to scroll to where the reader was.
let content: Promise<void> = Promise.resolve()

// setPageContent is for pages that fetch what they show. The promise must not
// reject: a page that shows an error is done, too.
export function setPageContent(fetching: Promise<void>) {
  content = fetching
}

// pageContentShown resolves once the content is on the page.
export async function pageContentShown() {
  await content
  await nextTick()
}
