export namespace application {
	
	export class Failure {
	    code: string;
	    message: string;
	    sessionLost: boolean;
	    outcomeUnknown: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Failure(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.sessionLost = source["sessionLost"];
	        this.outcomeUnknown = source["outcomeUnknown"];
	    }
	}
	export class ActionReply {
	    historyError?: Failure;
	    id: string;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new ActionReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.historyError = this.convertValues(source["historyError"], Failure);
	        this.id = source["id"];
	        this.error = this.convertValues(source["error"], Failure);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DraftChange {
	    row: number;
	    column: number;
	    text: string;
	    null: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DraftChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.row = source["row"];
	        this.column = source["column"];
	        this.text = source["text"];
	        this.null = source["null"];
	    }
	}
	export class ApplyRequest {
	    inspectionID: string;
	    changes: DraftChange[];
	
	    static createFrom(source: any = {}) {
	        return new ApplyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inspectionID = source["inspectionID"];
	        this.changes = this.convertValues(source["changes"], DraftChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Cell {
	    kind: string;
	    value: string;
	    unavailable: boolean;
	    byteLength: number;
	
	    static createFrom(source: any = {}) {
	        return new Cell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.value = source["value"];
	        this.unavailable = source["unavailable"];
	        this.byteLength = source["byteLength"];
	    }
	}
	export class Column {
	    name: string;
	    type: string;
	    nullable: boolean;
	    nullableKnown: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Column(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.nullable = source["nullable"];
	        this.nullableKnown = source["nullableKnown"];
	    }
	}
	export class ConnectionConfig {
	    engine?: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    password: string;
	    database: string;
	    tls: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.database = source["database"];
	        this.tls = source["tls"];
	    }
	}
	export class ConnectionInfo {
	    engine?: string;
	    id: string;
	    name: string;
	    address: string;
	    version: string;
	    database: string;
	    tls: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.address = source["address"];
	        this.version = source["version"];
	        this.database = source["database"];
	        this.tls = source["tls"];
	    }
	}
	export class ConnectionProfile {
	    engine?: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    database: string;
	    tls: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.database = source["database"];
	        this.tls = source["tls"];
	    }
	}
	export class ConnectionReply {
	    connection?: ConnectionInfo;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connection = this.convertValues(source["connection"], ConnectionInfo);
	        this.error = this.convertValues(source["error"], Failure);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ExecutionRequest {
	    recordHistory?: boolean;
	    editorID: string;
	    sql: string;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new ExecutionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recordHistory = source["recordHistory"];
	        this.editorID = source["editorID"];
	        this.sql = source["sql"];
	        this.mode = source["mode"];
	    }
	}
	
	export class HistoryEntry {
	    id: string;
	    schema: string;
	    mode: string;
	    sql: string;
	    recordedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.schema = source["schema"];
	        this.mode = source["mode"];
	        this.sql = source["sql"];
	        this.recordedAt = source["recordedAt"];
	    }
	}
	export class HistoryReply {
	    enabled: boolean;
	    notice: boolean;
	    entries: HistoryEntry[];
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new HistoryReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.notice = source["notice"];
	        this.entries = this.convertValues(source["entries"], HistoryEntry);
	        this.error = this.convertValues(source["error"], Failure);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableInfo {
	    name: string;
	    type: string;
	
	    static createFrom(source: any = {}) {
	        return new TableInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	    }
	}
	export class MetadataReply {
	    schemas: string[];
	    tables: TableInfo[];
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new MetadataReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemas = source["schemas"];
	        this.tables = this.convertValues(source["tables"], TableInfo);
	        this.error = this.convertValues(source["error"], Failure);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableColumn {
	    readOnly?: boolean;
	    name: string;
	    dataType: string;
	    nullable: boolean;
	    generated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TableColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.readOnly = source["readOnly"];
	        this.name = source["name"];
	        this.dataType = source["dataType"];
	        this.nullable = source["nullable"];
	        this.generated = source["generated"];
	    }
	}
	export class TableMetadata {
	    engine: string;
	    primaryKey: string[];
	    columns: TableColumn[];
	    editCandidate: boolean;
	    readOnlyReason: string;
	
	    static createFrom(source: any = {}) {
	        return new TableMetadata(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.primaryKey = source["primaryKey"];
	        this.columns = this.convertValues(source["columns"], TableColumn);
	        this.editCandidate = source["editCandidate"];
	        this.readOnlyReason = source["readOnlyReason"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class QueryResult {
	    table?: TableMetadata;
	    columns: Column[];
	    rows: Cell[][];
	    truncated: boolean;
	    notice: string;
	    affectedRows: string;
	    elapsedMS: number;
	
	    static createFrom(source: any = {}) {
	        return new QueryResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = this.convertValues(source["table"], TableMetadata);
	        this.columns = this.convertValues(source["columns"], Column);
	        this.rows = this.convertValues(source["rows"], Cell);
	        this.truncated = source["truncated"];
	        this.notice = source["notice"];
	        this.affectedRows = source["affectedRows"];
	        this.elapsedMS = source["elapsedMS"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OperationView {
	    id: string;
	    status: string;
	    result?: QueryResult;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new OperationView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.status = source["status"];
	        this.result = this.convertValues(source["result"], QueryResult);
	        this.error = this.convertValues(source["error"], Failure);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PostgresPreviewFilter {
	    column: string;
	    op: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new PostgresPreviewFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.column = source["column"];
	        this.op = source["op"];
	        this.value = source["value"];
	    }
	}
	export class PostgresPreviewRequest {
	    connectionID: string;
	    schema: string;
	    table: string;
	    filters: PostgresPreviewFilter[];
	    sortColumn: string;
	    sortDirection: string;
	
	    static createFrom(source: any = {}) {
	        return new PostgresPreviewRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionID = source["connectionID"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.filters = this.convertValues(source["filters"], PostgresPreviewFilter);
	        this.sortColumn = source["sortColumn"];
	        this.sortDirection = source["sortDirection"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SavedProfile {
	    id: string;
	    connection: ConnectionProfile;
	    passwordSaved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SavedProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.connection = this.convertValues(source["connection"], ConnectionProfile);
	        this.passwordSaved = source["passwordSaved"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProfileReply {
	    profile?: SavedProfile;
	    error?: Failure;
	    cancelled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProfileReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile = this.convertValues(source["profile"], SavedProfile);
	        this.error = this.convertValues(source["error"], Failure);
	        this.cancelled = source["cancelled"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProfilesReply {
	    profiles: SavedProfile[];
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new ProfilesReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profiles = this.convertValues(source["profiles"], SavedProfile);
	        this.error = this.convertValues(source["error"], Failure);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SQLDraft {
	    engine?: string;
	    database?: string;
	    id: string;
	    address: string;
	    schema: string;
	    mode: string;
	    sql: string;
	
	    static createFrom(source: any = {}) {
	        return new SQLDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.database = source["database"];
	        this.id = source["id"];
	        this.address = source["address"];
	        this.schema = source["schema"];
	        this.mode = source["mode"];
	        this.sql = source["sql"];
	    }
	}
	export class RecoveryReply {
	    epoch: string;
	    drafts: SQLDraft[];
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new RecoveryReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.epoch = source["epoch"];
	        this.drafts = this.convertValues(source["drafts"], SQLDraft);
	        this.error = this.convertValues(source["error"], Failure);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SaveProfileRequest {
	    id: string;
	    connection: ConnectionProfile;
	    passwordMode: string;
	    password: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveProfileRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.connection = this.convertValues(source["connection"], ConnectionProfile);
	        this.passwordMode = source["passwordMode"];
	        this.password = source["password"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SaveQueryRequest {
	    editorID: string;
	    name: string;
	    mode: string;
	    sql: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveQueryRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.editorID = source["editorID"];
	        this.name = source["name"];
	        this.mode = source["mode"];
	        this.sql = source["sql"];
	    }
	}
	
	export class SavedQuery {
	    id: string;
	    name: string;
	    schema: string;
	    mode: string;
	    sql: string;
	
	    static createFrom(source: any = {}) {
	        return new SavedQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.schema = source["schema"];
	        this.mode = source["mode"];
	        this.sql = source["sql"];
	    }
	}
	export class SavedQueriesReply {
	    queries: SavedQuery[];
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new SavedQueriesReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.queries = this.convertValues(source["queries"], SavedQuery);
	        this.error = this.convertValues(source["error"], Failure);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	

}

