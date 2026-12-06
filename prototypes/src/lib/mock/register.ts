import { addService } from './service-detail.svelte'
import type { ScenarioId } from './scenario.svelte'
import type { Server } from './types'
export async function connectService(s:ScenarioId,server:Server){addService(s,server,5);return ''}
export async function registerCLI(s:ScenarioId,server:Server,_token:string){addService(s,server,3);return server.command_sha256??''}
export async function importSpec(s:ScenarioId,server:Server,_spec:string,_url:string,ops:string[]){const n=ops.length||12;addService(s,server,n);return n}
