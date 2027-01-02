# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html), with the pre-1.0
caveat that a minor version may break something. Pin what you deploy.

History before `0.1.0` is not reconstructed here; `git log` is the record for
that period, and this file starts where the versioned releases do.

## [Unreleased]

## [0.2.0] - 2027-01-01

Fixes sign-in with OAuth for new users, and updates libraries, among them
Mermaid 13 and PocketBase 0.44. If your wiki has an OAuth provider, upgrade
soon. To upgrade, replace the binary or the image and restart; there are no new
migrations. If your pages have diagrams, look them over afterwards.

### Fixed

- **The first sign-in of a new user with OAuth no longer stops the wiki.** It
  never finished, and after it nobody could save anything until a restart.
  Password sign-in, and users who had signed in with OAuth before, were not
  affected.
- The audit log records the address a request came from. It was always
  `unknown`. Behind a reverse proxy, set the header your proxy sends in the
  PocketBase admin UI, under Settings → Application → User IP proxy headers.
  Until you do, records have the address of the proxy. Set it only if nobody
  can reach the wiki except through the proxy, because anyone can send a header.

### Changed

- **Diagrams are drawn by Mermaid 13.** They look much as before,
  but the label font, spacing and the position of some boxes can differ, and
  the bars in Gantt charts are paler.
- Diagram labels now show `$$math$$`, `fa:` icons and HTML such as `<span>` or
  `<small>` as plain text. `<b>`, `<i>`, `<br>` and links still work.
- You stay signed in while a wiki page is open: the session renews itself
  shortly before it expires.

## [0.1.1] - 2026-12-25

Two fixes and updated libraries. To upgrade, replace the binary or the image
and restart; there are no new migrations.

### Fixed

- **Back returns you to where you were reading.** After a visit to Recent
  changes, the editor or a shorter page, it left you at the top of the page.
  Going back to Recent changes keeps your place in the list, and reloading a
  page keeps your place on it.
- Going back twice quickly on a slow connection could show the text of one page
  under the address of another.

### Changed

- The default font comes from a new list in Tailwind CSS 4.3.5. Text looks the
  same on Windows; on Linux and Android the font may look slightly different.

## [0.1.0] - 2026-12-25

First tagged release, and the first one you do not have to compile yourself.
The wiki has been in development since May; this tag marks the point at which
it is packaged for other people to run.

### Upgrading from a build of `main`

Copy `pb_data/`, replace the binary and restart. New migrations apply when
`serve` starts.

- **Restricted pages with no group are now for admins only.** They were open to
  anyone who has no group, anonymous visitors included, even with
  `require_login` on. A page gets into that state when it is saved as
  restricted without a group, or when its last group is deleted. Give such a
  page a group if others should read it.
- **The container image starts, and keeps its data in the volume.** It tried to
  create `pb_data` in `/usr/local/bin`, which its user cannot write to. If you
  ran it as root, your data is in `/usr/local/bin/pb_data` inside the container:
  copy it out before you replace the container. The binary is now
  `/home/pbwiki/pb-wiki`, so change any `docker exec` command that names the
  old path.

### Added

Summarising the state at first tag rather than the path to it:

- **One binary.** PocketBase, SQLite and the Vue app, for Linux, macOS, Windows
  and FreeBSD, and a container image for amd64 and arm64.
- **Markdown pages in a tree of paths**, with a split-pane editor, pasted and
  uploaded images, callouts, Mermaid diagrams, YouTube embeds, and links to
  every heading. Moving a page can take its whole subtree along.
- **Access per page**: public, private, or restricted to groups. New pages
  inherit it from their parent, and images follow the page they are in. It is
  enforced by PocketBase collection rules, so the API, search, counts and
  realtime updates all agree.
- **Roles** (admin, editor, viewer), and sign-in by password or any OAuth
  provider PocketBase supports.
- **Search** over titles, paths and page text.
- **History.** Every edit with who made it, restore of an earlier revision, and
  for admins, restore of deleted pages for as long as the audit log keeps them
  (one year by default).
- **Recent changes, subpages, and "What links here"** for finding your way
  around.
- **`pb-wiki import`** loads a folder of markdown files, reports links that lead
  nowhere, and updates pages in place when run again. `scripts/mkdocs-convert`
  in the repository prepares an MkDocs site for it.

[Unreleased]: https://github.com/skeeeon/pb-wiki/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/skeeeon/pb-wiki/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/skeeeon/pb-wiki/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/skeeeon/pb-wiki/releases/tag/v0.1.0
