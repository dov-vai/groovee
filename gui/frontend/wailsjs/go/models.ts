export namespace audio {
	
	export class Source {
	    Name: string;
	    Description: string;
	    Monitor: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Source(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Name = source["Name"];
	        this.Description = source["Description"];
	        this.Monitor = source["Monitor"];
	    }
	}

}

export namespace config {
	
	export class Theme {
	    preset?: string;
	    gradient?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Theme(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preset = source["preset"];
	        this.gradient = source["gradient"];
	    }
	}
	export class BassBounce {
	    attack: number;
	    release: number;
	    bassCutoffHz: number;
	    gain: number;
	    contrast: number;
	    theme: Theme;
	
	    static createFrom(source: any = {}) {
	        return new BassBounce(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.attack = source["attack"];
	        this.release = source["release"];
	        this.bassCutoffHz = source["bassCutoffHz"];
	        this.gain = source["gain"];
	        this.contrast = source["contrast"];
	        this.theme = this.convertValues(source["theme"], Theme);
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
	export class Audio {
	    fps: number;
	    effect: string;
	    bassBounce: BassBounce;
	
	    static createFrom(source: any = {}) {
	        return new Audio(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fps = source["fps"];
	        this.effect = source["effect"];
	        this.bassBounce = this.convertValues(source["bassBounce"], BassBounce);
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
	export class BarConfig {
	    start: number;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new BarConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.start = source["start"];
	        this.count = source["count"];
	    }
	}
	
	export class Capture {
	    restoreToken?: string;
	    audioSource: string;
	
	    static createFrom(source: any = {}) {
	        return new Capture(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.restoreToken = source["restoreToken"];
	        this.audioSource = source["audioSource"];
	    }
	}
	export class SegmentColor {
	    color: string;
	    kelvin: number;
	    brightness: number;
	
	    static createFrom(source: any = {}) {
	        return new SegmentColor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.color = source["color"];
	        this.kelvin = source["kelvin"];
	        this.brightness = source["brightness"];
	    }
	}
	export class Color {
	    segments: SegmentColor[];
	
	    static createFrom(source: any = {}) {
	        return new Color(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.segments = this.convertValues(source["segments"], SegmentColor);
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
	export class Session {
	    onLock: string;
	    onExit: string;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.onLock = source["onLock"];
	        this.onExit = source["onExit"];
	    }
	}
	export class DIY {
	    effects: string[];
	    colors: string[];
	    speed: number;
	
	    static createFrom(source: any = {}) {
	        return new DIY(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.effects = source["effects"];
	        this.colors = source["colors"];
	        this.speed = source["speed"];
	    }
	}
	export class Music {
	    preset: string;
	    sensitivity: number;
	    soft: boolean;
	    fixedColor: boolean;
	    pieceColors?: string[];
	    colors: string[];
	
	    static createFrom(source: any = {}) {
	        return new Music(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preset = source["preset"];
	        this.sensitivity = source["sensitivity"];
	        this.soft = source["soft"];
	        this.fixedColor = source["fixedColor"];
	        this.pieceColors = source["pieceColors"];
	        this.colors = source["colors"];
	    }
	}
	export class Scene {
	    name: string;
	    code: number;
	    param: string;
	
	    static createFrom(source: any = {}) {
	        return new Scene(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.code = source["code"];
	        this.param = source["param"];
	    }
	}
	export class Video {
	    fps: number;
	    edgeFrac: number;
	    smoothing: number;
	    fadeOut: number;
	    saturation: number;
	    gammaCorrect: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Video(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fps = source["fps"];
	        this.edgeFrac = source["edgeFrac"];
	        this.smoothing = source["smoothing"];
	        this.fadeOut = source["fadeOut"];
	        this.saturation = source["saturation"];
	        this.gammaCorrect = source["gammaCorrect"];
	    }
	}
	export class LayoutConfig {
	    segments: number;
	    bars: BarConfig[];
	
	    static createFrom(source: any = {}) {
	        return new LayoutConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.segments = source["segments"];
	        this.bars = this.convertValues(source["bars"], BarConfig);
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
	export class Placement {
	    side: string;
	    lying: boolean;
	    reversed: boolean;
	    off?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Placement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.side = source["side"];
	        this.lying = source["lying"];
	        this.reversed = source["reversed"];
	        this.off = source["off"];
	    }
	}
	export class DeviceConfig {
	    ip: string;
	    model: string;
	    name?: string;
	    placement?: Placement[];
	    layout?: LayoutConfig;
	    mode: string;
	    deviceMode?: string;
	    video: Video;
	    audio: Audio;
	    scene?: Scene;
	    music: Music;
	    color: Color;
	    diy: DIY;
	
	    static createFrom(source: any = {}) {
	        return new DeviceConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.model = source["model"];
	        this.name = source["name"];
	        this.placement = this.convertValues(source["placement"], Placement);
	        this.layout = this.convertValues(source["layout"], LayoutConfig);
	        this.mode = source["mode"];
	        this.deviceMode = source["deviceMode"];
	        this.video = this.convertValues(source["video"], Video);
	        this.audio = this.convertValues(source["audio"], Audio);
	        this.scene = this.convertValues(source["scene"], Scene);
	        this.music = this.convertValues(source["music"], Music);
	        this.color = this.convertValues(source["color"], Color);
	        this.diy = this.convertValues(source["diy"], DIY);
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
	export class Config {
	    devices: DeviceConfig[];
	    session: Session;
	    capture: Capture;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.devices = this.convertValues(source["devices"], DeviceConfig);
	        this.session = this.convertValues(source["session"], Session);
	        this.capture = this.convertValues(source["capture"], Capture);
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

export namespace govee {
	
	export class DIYFormat {
	    combos: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DIYFormat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.combos = source["combos"];
	    }
	}
	export class DIYStyle {
	    name: string;
	    label: string;
	
	    static createFrom(source: any = {}) {
	        return new DIYStyle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.label = source["label"];
	    }
	}
	export class Device {
	    MAC: string;
	    Model: string;
	    IP: string;
	    Port: number;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.MAC = source["MAC"];
	        this.Model = source["Model"];
	        this.IP = source["IP"];
	        this.Port = source["Port"];
	    }
	}
	export class MusicPreset {
	    name: string;
	    label: string;
	    colorList: boolean;
	    style: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MusicPreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.label = source["label"];
	        this.colorList = source["colorList"];
	        this.style = source["style"];
	    }
	}
	export class Features {
	    musicPresets: MusicPreset[];
	    segmentColors: number;
	    diyStyles: DIYStyle[];
	    diy: DIYFormat;
	
	    static createFrom(source: any = {}) {
	        return new Features(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.musicPresets = this.convertValues(source["musicPresets"], MusicPreset);
	        this.segmentColors = source["segmentColors"];
	        this.diyStyles = this.convertValues(source["diyStyles"], DIYStyle);
	        this.diy = this.convertValues(source["diy"], DIYFormat);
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

export namespace panels {
	
	export class PieceInfo {
	    name: string;
	    canLie: boolean;
	    side: string;
	    crop: number[];
	    canSwitch: boolean;
	    colorSegments: number[];
	
	    static createFrom(source: any = {}) {
	        return new PieceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.canLie = source["canLie"];
	        this.side = source["side"];
	        this.crop = source["crop"];
	        this.canSwitch = source["canSwitch"];
	        this.colorSegments = source["colorSegments"];
	    }
	}
	export class Product {
	    model: string;
	    name: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new Product(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	    }
	}

}

export namespace scenes {
	
	export class Scene {
	    name: string;
	    code: number;
	    param: string;
	    icon: string;
	    iconActive: string;
	
	    static createFrom(source: any = {}) {
	        return new Scene(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.code = source["code"];
	        this.param = source["param"];
	        this.icon = source["icon"];
	        this.iconActive = source["iconActive"];
	    }
	}
	export class Category {
	    name: string;
	    scenes: Scene[];
	
	    static createFrom(source: any = {}) {
	        return new Category(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.scenes = this.convertValues(source["scenes"], Scene);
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

