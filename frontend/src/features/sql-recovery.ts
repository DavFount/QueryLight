import { ref } from 'vue'
import type { application } from '../../wailsjs/go/models'
import { checked, db, message } from '../services/database'

export type SQLDraft = application.SQLDraft

export function useSQLRecovery() {
  const epoch = ref('')
  const drafts = ref<SQLDraft[]>([])
  const error = ref('')
  const busy = ref(false)
  let pending: Promise<unknown> = Promise.resolve()

  function queue<T>(action: () => Promise<T>): Promise<T> {
    const next = pending.then(action)
    pending = next.catch(() => {})
    return next
  }

  async function load() {
    busy.value = true
    try {
      await queue(async () => receive(await db.ListRecovery()))
    } catch (cause) {
      error.value = message(cause)
    } finally {
      busy.value = false
    }
  }

  async function setEnabled(enabled: boolean) {
    busy.value = true
    try {
      await queue(async () => receive(await db.SetRecoveryEnabled(enabled)))
      return true
    } catch (cause) {
      error.value = message(cause)
      return false
    } finally {
      busy.value = false
    }
  }

  function receive(reply: application.RecoveryReply) {
    checked(reply)
    epoch.value = reply.epoch
    drafts.value = reply.drafts ?? []
    error.value = ''
  }

  async function checkpoint(draft: SQLDraft) {
    const revision = epoch.value
    if (!revision) return
    await queue(async () => {
      if (revision !== epoch.value) return
      checked(await db.CheckpointSQL(revision, draft))
      const remaining = drafts.value.filter((item) => item.id !== draft.id)
      drafts.value = draft.sql.trim() ? [...remaining, draft] : remaining
    })
  }

  async function discard(id: string) {
    await queue(async () => {
      if (!epoch.value) return
      checked(await db.DeleteSQLDraft(epoch.value, id))
      drafts.value = drafts.value.filter((item) => item.id !== id)
    })
  }

  return { epoch, drafts, error, busy, load, setEnabled, checkpoint, discard }
}
