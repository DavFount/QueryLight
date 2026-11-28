package main

import "querylight/internal/application"

func (a *App) ListRecovery() application.RecoveryReply {
	return a.recovery.List()
}

func (a *App) SetRecoveryEnabled(enabled bool) application.RecoveryReply {
	return a.recovery.SetEnabled(enabled)
}

func (a *App) CheckpointSQL(epoch string, draft application.SQLDraft) application.ActionReply {
	return a.recovery.Checkpoint(epoch, draft)
}

func (a *App) DeleteSQLDraft(epoch, id string) application.ActionReply {
	return a.recovery.Delete(epoch, id)
}
