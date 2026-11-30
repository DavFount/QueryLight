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
	export class AccessCheckReply {
	    granted: string[];
	    allowed: boolean;
	    direct: boolean;
	    error?: Failure;
	    owner: string;
	    ownerAccess: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AccessCheckReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.granted = source["granted"];
	        this.allowed = source["allowed"];
	        this.direct = source["direct"];
	        this.error = this.convertValues(source["error"], Failure);
	        this.owner = source["owner"];
	        this.ownerAccess = source["ownerAccess"];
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
	export class AccessMembership {
	    name: string;
	    host: string;
	    admin: boolean;
	    inherit: boolean;
	    setRole: boolean;
	    default: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AccessMembership(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.host = source["host"];
	        this.admin = source["admin"];
	        this.inherit = source["inherit"];
	        this.setRole = source["setRole"];
	        this.default = source["default"];
	    }
	}
	export class AccessMembershipsReply {
	    memberships: AccessMembership[];
	    truncated: boolean;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new AccessMembershipsReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.memberships = this.convertValues(source["memberships"], AccessMembership);
	        this.truncated = source["truncated"];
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
	export class AccessPrincipal {
	    name: string;
	    host: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new AccessPrincipal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.host = source["host"];
	        this.kind = source["kind"];
	    }
	}
	export class AccessPrincipalsReply {
	    principals: AccessPrincipal[];
	    truncated: boolean;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new AccessPrincipalsReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.principals = this.convertValues(source["principals"], AccessPrincipal);
	        this.truncated = source["truncated"];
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
	export class AccessRequest {
	    connectionID: string;
	    action: string;
	    role: string;
	    host: string;
	    scope: string;
	    schema: string;
	    object: string;
	    privilege: string;
	    privileges: string[];
	    password: string;
	    roleKind: string;
	    grantedRole: string;
	    grantedHost: string;
	
	    static createFrom(source: any = {}) {
	        return new AccessRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionID = source["connectionID"];
	        this.action = source["action"];
	        this.role = source["role"];
	        this.host = source["host"];
	        this.scope = source["scope"];
	        this.schema = source["schema"];
	        this.object = source["object"];
	        this.privilege = source["privilege"];
	        this.privileges = source["privileges"];
	        this.password = source["password"];
	        this.roleKind = source["roleKind"];
	        this.grantedRole = source["grantedRole"];
	        this.grantedHost = source["grantedHost"];
	    }
	}
	export class AccountClientHostReply {
	    host: string;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new AccountClientHostReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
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
	export class InsertValue {
	    column: string;
	    mode: string;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new InsertValue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.column = source["column"];
	        this.mode = source["mode"];
	        this.text = source["text"];
	    }
	}
	export class InsertDraft {
	    values: InsertValue[];
	
	    static createFrom(source: any = {}) {
	        return new InsertDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.values = this.convertValues(source["values"], InsertValue);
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
	export class ApplyRequest {
	    deletes: number[];
	    inserts: InsertDraft[];
	    inspectionID: string;
	    changes: DraftChange[];
	
	    static createFrom(source: any = {}) {
	        return new ApplyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deletes = source["deletes"];
	        this.inserts = this.convertValues(source["inserts"], InsertDraft);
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
	export class CSVColumnMapping {
	    source: number;
	    column: string;
	    empty: string;
	
	    static createFrom(source: any = {}) {
	        return new CSVColumnMapping(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.column = source["column"];
	        this.empty = source["empty"];
	    }
	}
	export class CSVImportRequest {
	    token: string;
	    delimiter: string;
	    header: boolean;
	    mappings: CSVColumnMapping[];
	
	    static createFrom(source: any = {}) {
	        return new CSVImportRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.delimiter = source["delimiter"];
	        this.header = source["header"];
	        this.mappings = this.convertValues(source["mappings"], CSVColumnMapping);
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
	export class CSVSampleRow {
	    line: number;
	    values: string[];
	
	    static createFrom(source: any = {}) {
	        return new CSVSampleRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.values = source["values"];
	    }
	}
	export class CSVPreviewReply {
	    headers: string[];
	    sample: CSVSampleRow[];
	    rowCount: number;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new CSVPreviewReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.headers = source["headers"];
	        this.sample = this.convertValues(source["sample"], CSVSampleRow);
	        this.rowCount = source["rowCount"];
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
	
	export class CSVSourceReply {
	    token: string;
	    name: string;
	    cancelled: boolean;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new CSVSourceReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.name = source["name"];
	        this.cancelled = source["cancelled"];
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
	export class ColumnTypeChoice {
	    value: string;
	    label: string;
	    group: string;
	    argument: string;
	
	    static createFrom(source: any = {}) {
	        return new ColumnTypeChoice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.value = source["value"];
	        this.label = source["label"];
	        this.group = source["group"];
	        this.argument = source["argument"];
	    }
	}
	export class ColumnTypesReply {
	    types: ColumnTypeChoice[];
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new ColumnTypesReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.types = this.convertValues(source["types"], ColumnTypeChoice);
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
	export class CreateColumn {
	    name: string;
	    type: string;
	    nullable: boolean;
	    primaryKey: boolean;
	    defaultMode: string;
	    defaultValue: string;
	
	    static createFrom(source: any = {}) {
	        return new CreateColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.nullable = source["nullable"];
	        this.primaryKey = source["primaryKey"];
	        this.defaultMode = source["defaultMode"];
	        this.defaultValue = source["defaultValue"];
	    }
	}
	export class CreateDatabaseRequest {
	    connectionID: string;
	    name: string;
	    confirmation: string;
	
	    static createFrom(source: any = {}) {
	        return new CreateDatabaseRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionID = source["connectionID"];
	        this.name = source["name"];
	        this.confirmation = source["confirmation"];
	    }
	}
	export class CreateObjectRequest {
	    connectionID: string;
	    schema: string;
	    table: string;
	    columns: CreateColumn[];
	
	    static createFrom(source: any = {}) {
	        return new CreateObjectRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionID = source["connectionID"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.columns = this.convertValues(source["columns"], CreateColumn);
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
	export class CreatePreview {
	    sql: string;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new CreatePreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sql = source["sql"];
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
	export class DatabaseStatus {
	    exists: boolean;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new DatabaseStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exists = source["exists"];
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
	
	export class DropTableRequest {
	    connectionID: string;
	    schema: string;
	    table: string;
	    confirmation: string;
	
	    static createFrom(source: any = {}) {
	        return new DropTableRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionID = source["connectionID"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.confirmation = source["confirmation"];
	    }
	}
	export class ExecutionRequest {
	    transaction?: string;
	    recordHistory?: boolean;
	    editorID: string;
	    sql: string;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new ExecutionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.transaction = source["transaction"];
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
	    insertable?: boolean;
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
	        this.insertable = source["insertable"];
	        this.readOnly = source["readOnly"];
	        this.name = source["name"];
	        this.dataType = source["dataType"];
	        this.nullable = source["nullable"];
	        this.generated = source["generated"];
	    }
	}
	export class TableMetadata {
	    deleteCandidate?: boolean;
	    insertCandidate?: boolean;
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
	        this.deleteCandidate = source["deleteCandidate"];
	        this.insertCandidate = source["insertCandidate"];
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
	    nextOffset?: number;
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
	        this.nextOffset = source["nextOffset"];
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
	    transactionNotice?: string;
	    transactionState?: string;
	    id: string;
	    status: string;
	    result?: QueryResult;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new OperationView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.transactionNotice = source["transactionNotice"];
	        this.transactionState = source["transactionState"];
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
	export class Preferences {
	    version: number;
	    sqlMode: string;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new Preferences(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.sqlMode = source["sqlMode"];
	        this.pageSize = source["pageSize"];
	    }
	}
	export class PreferencesReply {
	    preferences: Preferences;
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new PreferencesReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preferences = this.convertValues(source["preferences"], Preferences);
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
	export class RenameTableRequest {
	    connectionID: string;
	    schema: string;
	    table: string;
	    newName: string;
	
	    static createFrom(source: any = {}) {
	        return new RenameTableRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionID = source["connectionID"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.newName = source["newName"];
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
	
	export class StructureColumn {
	    name: string;
	    type: string;
	    nullable: boolean;
	    default: string;
	    hasDefault: boolean;
	
	    static createFrom(source: any = {}) {
	        return new StructureColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.nullable = source["nullable"];
	        this.default = source["default"];
	        this.hasDefault = source["hasDefault"];
	    }
	}
	export class StructureKey {
	    name: string;
	    kind: string;
	    columns: string;
	
	    static createFrom(source: any = {}) {
	        return new StructureKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.columns = source["columns"];
	    }
	}
	export class StructureReply {
	    owner: string;
	    columns: StructureColumn[];
	    constraints: StructureKey[];
	    indexes: StructureKey[];
	    error?: Failure;
	
	    static createFrom(source: any = {}) {
	        return new StructureReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.columns = this.convertValues(source["columns"], StructureColumn);
	        this.constraints = this.convertValues(source["constraints"], StructureKey);
	        this.indexes = this.convertValues(source["indexes"], StructureKey);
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
	
	export class TableDesignRequest {
	    connectionID: string;
	    schema: string;
	    table: string;
	    action: string;
	    column: CreateColumn;
	    existing: string;
	    confirmation: string;
	    columns: string[];
	    referenceSchema: string;
	    referenceTable: string;
	    referenceColumn: string;
	    comparison: string;
	    checkValue: string;
	
	    static createFrom(source: any = {}) {
	        return new TableDesignRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionID = source["connectionID"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.action = source["action"];
	        this.column = this.convertValues(source["column"], CreateColumn);
	        this.existing = source["existing"];
	        this.confirmation = source["confirmation"];
	        this.columns = source["columns"];
	        this.referenceSchema = source["referenceSchema"];
	        this.referenceTable = source["referenceTable"];
	        this.referenceColumn = source["referenceColumn"];
	        this.comparison = source["comparison"];
	        this.checkValue = source["checkValue"];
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
	
	
	export class TablePreviewFilter {
	    column: string;
	    op: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new TablePreviewFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.column = source["column"];
	        this.op = source["op"];
	        this.value = source["value"];
	    }
	}
	export class TablePreviewRequest {
	    offset?: number;
	    pageSize?: number;
	    connectionID: string;
	    schema: string;
	    table: string;
	    filters: TablePreviewFilter[];
	    sortColumn: string;
	    sortDirection: string;
	
	    static createFrom(source: any = {}) {
	        return new TablePreviewRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.offset = source["offset"];
	        this.pageSize = source["pageSize"];
	        this.connectionID = source["connectionID"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.filters = this.convertValues(source["filters"], TablePreviewFilter);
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

}

