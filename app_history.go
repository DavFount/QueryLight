package main

import "querylight/internal/application"

func (a *App) ListHistory(id string) application.HistoryReply {
	return a.service.ListHistory(id)
}

func (a *App) SetHistoryEnabled(id string, enabled bool) application.HistoryReply {
	return a.service.SetHistoryEnabled(id, enabled)
}

func (a *App) ClearHistory(id string) application.HistoryReply {
	return a.service.ClearHistory(id)
}
