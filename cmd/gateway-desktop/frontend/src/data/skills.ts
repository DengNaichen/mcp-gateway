import { session } from './session.svelte'
export const skills = (_: string) => session.boot.skills ?? []
