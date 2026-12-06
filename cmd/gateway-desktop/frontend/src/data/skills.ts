import { session } from './session.svelte'
export const skills = (_: string) => session.boot.skills ?? []

import { mutate } from './service-detail.svelte'
import type { Skill } from './types'
export const persistSkill = (skill: Skill) => mutate<Skill>('SaveSkill', skill)
export const removeSkill = (id: string) => mutate<void>('RemoveSkill', id)
