export namespace main {
	
	export class Password {
	    id: number;
	    title: string;
	    account: string;
	    passwd: string;
	    remark: string;
	
	    static createFrom(source: any = {}) {
	        return new Password(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.account = source["account"];
	        this.passwd = source["passwd"];
	        this.remark = source["remark"];
	    }
	}

}

