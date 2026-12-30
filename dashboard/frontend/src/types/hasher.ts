/**
 * Re-export canonical Hasher API contract models from models.gen.ts.
 */
export type {
  HasherWrapRequest,
  HasherCommandRequest,
  HasherCommandResponse,
} from './models.gen'

export interface HasherWrapResponse {
  status: string
  name: string
  remote: string
  hashes?: string[] | string
  max_age?: string
  message?: string
  error?: string
}

export type HasherCommandName = 'dump' | 'fulldump' | 'drop' | 'import' | 'stickyimport'
