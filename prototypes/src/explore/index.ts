// Open explorations. Each lives in src/explore/<id>/ with Explore.svelte
// (usually a <Compare>) and a README.md for the design rationale. When a
// decision ships to the desktop app, port the winner into src/pages/ and
// delete the exploration; the native app stays the source of truth.
import type { Component } from 'svelte'

export type Exploration = {
  id: string
  title: string
  summary: string
  load: () => Promise<{ default: Component }>
}

export const explorations: Exploration[] = []
