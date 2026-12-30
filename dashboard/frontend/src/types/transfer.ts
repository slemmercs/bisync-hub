/**
 * Re-export canonical Transfer API contract models from models.gen.ts.
 */
export type {
  TransferJobStats,
  TransferPreviewCounts,
  TransferDryRunPreview,
  TransferJob,
  TransferListResponse,
  TransferRequest,
} from './models.gen'

export type TransferOperation = 'copy' | 'sync' | 'move' | 'copyfile' | 'movefile'

export type TransferStatus =
  | 'pending'
  | 'waiting_for_sync'
  | 'running'
  | 'succeeded'
  | 'failed'
  | 'cancelled'

export function requiresDryRun(op: TransferOperation | string): boolean {
  return op === 'sync' || op === 'move' || op === 'movefile'
}

export function isTerminalStatus(status: TransferStatus | string): boolean {
  return status === 'succeeded' || status === 'failed' || status === 'cancelled'
}
