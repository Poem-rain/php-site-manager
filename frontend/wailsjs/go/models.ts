export namespace main {
	
	export class ActionEntry {
	    time: string;
	    site: string;
	    action: string;
	    status: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new ActionEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.site = source["site"];
	        this.action = source["action"];
	        this.status = source["status"];
	        this.detail = source["detail"];
	    }
	}
	export class PortProcess {
	    container: string;
	    port: number;
	    pid: number;
	    status: string;
	    command: string;
	    cwd: string;
	
	    static createFrom(source: any = {}) {
	        return new PortProcess(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.container = source["container"];
	        this.port = source["port"];
	        this.pid = source["pid"];
	        this.status = source["status"];
	        this.command = source["command"];
	        this.cwd = source["cwd"];
	    }
	}
	export class ProcessInfo {
	    pid: number;
	    status: string;
	    command: string;
	    cwd: string;
	    dirMatch: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProcessInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.status = source["status"];
	        this.command = source["command"];
	        this.cwd = source["cwd"];
	        this.dirMatch = source["dirMatch"];
	    }
	}
	export class Site {
	    id: string;
	    name: string;
	    container: string;
	    port: number;
	    directory: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new Site(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.container = source["container"];
	        this.port = source["port"];
	        this.directory = source["directory"];
	        this.command = source["command"];
	    }
	}
	export class SiteView {
	    id: string;
	    name: string;
	    container: string;
	    port: number;
	    directory: string;
	    command: string;
	    running: boolean;
	    processes: ProcessInfo[];
	    lastError: string;
	
	    static createFrom(source: any = {}) {
	        return new SiteView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.container = source["container"];
	        this.port = source["port"];
	        this.directory = source["directory"];
	        this.command = source["command"];
	        this.running = source["running"];
	        this.processes = this.convertValues(source["processes"], ProcessInfo);
	        this.lastError = source["lastError"];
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

