package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"querylight/internal/application"
)

// App struct
type App struct {
	service    *application.Service
	profiles   *application.ProfileStore
	recovery   *application.RecoveryStore
	ctx        context.Context
	closeGuard closeGuard
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{}
}

// startup composes the backend with the desktop lifetime context.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.service = application.NewDesktopService(ctx)
	a.profiles = application.NewProfileStore()
	a.recovery = application.NewRecoveryStore()
}

func (a *App) shutdown(context.Context) { a.service.Shutdown() }
func (a *App) beforeClose(ctx context.Context) bool {
	block, token := a.closeGuard.request(a.service != nil && a.service.HasOpenWork())
	if token != "" {
		runtime.EventsEmit(ctx, "querylight:close-requested", token)
	}
	return block
}

func (a *App) CancelApplicationClose(token string) {
	a.closeGuard.dismiss(token)
}

func (a *App) ConfirmApplicationClose(token string) application.ActionReply {
	if !a.closeGuard.approve(token) {
		return application.ActionReply{Error: &application.Failure{Code: "expired", Message: "This close request expired. Close the window again to confirm."}}
	}
	runtime.Quit(a.ctx)
	return application.ActionReply{}
}
func (a *App) Connect(c application.ConnectionConfig) application.ConnectionReply {
	return a.service.Connect(c, false)
}
func (a *App) TestConnection(c application.ConnectionConfig) application.ConnectionReply {
	return a.service.Connect(c, true)
}
func (a *App) Disconnect(id string) application.ActionReply    { return a.service.Disconnect(id) }
func (a *App) ListSchemas(id string) application.MetadataReply { return a.service.ListSchemas(id) }
func (a *App) ListTables(id, schema string) application.MetadataReply {
	return a.service.ListTables(id, schema)
}
func (a *App) OpenEditor(id, schema string) application.ActionReply {
	return a.service.OpenEditor(id, schema)
}
func (a *App) CloseEditor(id string) application.ActionReply { return a.service.CloseEditor(id) }
func (a *App) StartExecution(req application.ExecutionRequest) application.ActionReply {
	return a.service.StartExecution(req)
}
func (a *App) StartInspection(id, schema, table string) application.ActionReply {
	return a.service.StartInspection(id, schema, table)
}
func (a *App) StartTablePreview(req application.TablePreviewRequest) application.ActionReply {
	return a.service.StartTablePreview(req)
}
func (a *App) GetOperation(id string) application.OperationView { return a.service.GetOperation(id) }
func (a *App) CancelOperation(id string) application.ActionReply {
	return a.service.CancelOperation(id)
}
func (a *App) ReleaseOperation(id string) application.ActionReply {
	return a.service.ReleaseOperation(id)
}

func (a *App) StartApply(req application.ApplyRequest) application.ActionReply {
	return a.service.StartApply(req)
}

func (a *App) PreviewCreateObject(req application.CreateObjectRequest) application.CreatePreview {
	return a.service.PreviewCreateObject(req)
}

func (a *App) StartCreateObject(req application.CreateObjectRequest) application.ActionReply {
	return a.service.StartCreateObject(req)
}

func (a *App) PreviewCreateDatabase(req application.CreateDatabaseRequest) application.CreatePreview {
	return a.service.PreviewCreateDatabase(req)
}
func (a *App) StartCreateDatabase(req application.CreateDatabaseRequest) application.ActionReply {
	return a.service.StartCreateDatabase(req)
}
func (a *App) CheckDatabase(req application.CreateDatabaseRequest) application.DatabaseStatus {
	return a.service.CheckDatabase(req)
}

func (a *App) GetPreferences() application.PreferencesReply {
	return application.DesktopPreferences(nil)
}

func (a *App) SavePreferences(next application.Preferences) application.PreferencesReply {
	return application.DesktopPreferences(&next)
}

func (a *App) PreviewTableRename(req application.RenameTableRequest) application.CreatePreview {
	return a.service.PreviewTableRename(req)
}

func (a *App) StartTableRename(req application.RenameTableRequest) application.ActionReply {
	return a.service.StartTableRename(req)
}

func (a *App) PreviewTableDrop(req application.DropTableRequest) application.CreatePreview {
	return a.service.PreviewTableDrop(req)
}

func (a *App) StartTableDrop(req application.DropTableRequest) application.ActionReply {
	return a.service.StartTableDrop(req)
}

func (a *App) PreviewTableDesign(req application.TableDesignRequest) application.CreatePreview {
	return a.service.PreviewTableDesign(req)
}

func (a *App) StartTableDesign(req application.TableDesignRequest) application.ActionReply {
	return a.service.StartTableDesign(req)
}

func (a *App) PreviewAccess(req application.AccessRequest) application.CreatePreview {
	return a.service.PreviewAccess(req)
}
func (a *App) StartAccess(req application.AccessRequest) application.ActionReply {
	return a.service.StartAccess(req)
}

func (a *App) ListColumnTypes(connectionID string) application.ColumnTypesReply {
	return a.service.ListColumnTypes(connectionID)
}

func (a *App) CheckAccess(req application.AccessRequest) application.AccessCheckReply {
	return a.service.CheckAccess(req)
}
func (a *App) FindAccessPrincipals(connectionID, search string) application.AccessPrincipalsReply {
	return a.service.FindAccessPrincipals(connectionID, search)
}
func (a *App) GetAccessMemberships(req application.AccessRequest) application.AccessMembershipsReply {
	return a.service.GetAccessMemberships(req)
}

func (a *App) AccountClientHost(connectionID string) application.AccountClientHostReply {
	return a.service.AccountClientHost(connectionID)
}

func (a *App) GetTableStructure(connectionID, schema, table string) application.StructureReply {
	return a.service.GetTableStructure(connectionID, schema, table)
}
