/**
 * FSM Storage Control Plane TypeScript contracts.
 * Re-exported from Go AST-generated models.gen.ts.
 */
import type { StateChangeEvent, FSMStatusPayload } from './models.gen'

export type { StateChangeEvent, FSMStatusPayload }

export type SyncFSMState =
  | 'IDLE'
  | 'QUEUED'
  | 'RUNNING'
  | 'REVIEW_REQUIRED'
  | 'RESOLVING'
  | 'COMPLETED'
  | 'ABORTED'

export function isFSMActive(state: SyncFSMState): boolean {
  return state === 'QUEUED' || state === 'RUNNING' || state === 'RESOLVING'
}

export function canFSMTrigger(state: SyncFSMState): boolean {
  return state === 'IDLE' || state === 'COMPLETED' || state === 'ABORTED'
}
