package main

import "querylight/internal/application"

func (a *App) ListSavedQueries(id string) application.SavedQueriesReply {
	return a.service.ListSavedQueries(id)
}

func (a *App) SaveQuery(req application.SaveQueryRequest) application.SavedQueriesReply {
	return a.service.SaveQuery(req)
}

func (a *App) RenameSavedQuery(connectionID, id, name string) application.SavedQueriesReply {
	return a.service.RenameSavedQuery(connectionID, id, name)
}

func (a *App) DeleteSavedQuery(connectionID, id string) application.SavedQueriesReply {
	return a.service.DeleteSavedQuery(connectionID, id)
}

func (a *App) UpdateSavedQuerySQL(connectionID, id, original, next string) application.SavedQueriesReply {
	return a.service.UpdateSavedQuerySQL(connectionID, id, original, next)
}
