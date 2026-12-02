import type { BackupScope } from './api'
import type { OpenListConnection } from './channels/openlist/api'
import type { S3Connection } from './channels/s3/api'
import type { BackupTypeSelection } from './components/BackupTypeModal'

export interface BackupResumeState {
  pendingBackupTypes: BackupTypeSelection
  pendingScope?: BackupScope
  pendingProfileIds: string[]
  openListConnection?: OpenListConnection | null
  s3Connection?: S3Connection | null
}

export interface BackupRouteState {
  backupResume?: BackupResumeState
}

export function createBackupRouteState(
  pendingBackupTypes: BackupTypeSelection,
  pendingProfileIds: string[],
  openListConnection?: OpenListConnection | null,
  s3Connection?: S3Connection | null,
  pendingScope: BackupScope = pendingProfileIds.length > 0 ? 'profiles' : 'full',
): BackupRouteState {
  return {
    backupResume: {
      pendingBackupTypes,
      pendingScope,
      pendingProfileIds: [...pendingProfileIds],
      openListConnection,
      s3Connection,
    },
  }
}
