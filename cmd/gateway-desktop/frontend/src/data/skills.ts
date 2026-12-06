import { session } from './session'
export const skills = (_: string) => session.boot.skills ?? []
