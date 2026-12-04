export namespace models {
	
	export class GenParams {
	    size: string;
	    responseFormat: string;
	    outputFormat: string;
	    watermark: boolean;
	    selfCorrection: boolean;
	    promptExtend: boolean;
	    concurrency: number;
	
	    static createFrom(source: any = {}) {
	        return new GenParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.size = source["size"];
	        this.responseFormat = source["responseFormat"];
	        this.outputFormat = source["outputFormat"];
	        this.watermark = source["watermark"];
	        this.selfCorrection = source["selfCorrection"];
	        this.promptExtend = source["promptExtend"];
	        this.concurrency = source["concurrency"];
	    }
	}
	export class Image {
	    id: number;
	    taskId: number;
	    index: number;
	    prompt: string;
	    status: string;
	    localPath: string;
	    remoteUrl: string;
	    errorMsg: string;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Image(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.taskId = source["taskId"];
	        this.index = source["index"];
	        this.prompt = source["prompt"];
	        this.status = source["status"];
	        this.localPath = source["localPath"];
	        this.remoteUrl = source["remoteUrl"];
	        this.errorMsg = source["errorMsg"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice) {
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
	export class Task {
	    id: number;
	    name: string;
	    status: string;
	    params: string;
	    total: number;
	    done: number;
	    failed: number;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Task(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.status = source["status"];
	        this.params = source["params"];
	        this.total = source["total"];
	        this.done = source["done"];
	        this.failed = source["failed"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice) {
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

