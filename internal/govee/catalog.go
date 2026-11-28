package govee

import "strings"

// Govee LAN never reports a device's segment count or physical geometry, so
// known models are described here. Only the H6046 is confirmed on hardware;
// the rest come from OpenRGB's Govee table (RGBController_Govee.cpp), whose
// H6046 entry matched our measurement. Unknown models fall back to a
// single-bar layout at DefaultSegmentCount.
//
// Names and images come from Govee's "Devices Supporting PC" list
// (desktop.govee.com/desktop/devices). The images are Govee's own artwork,
// so groovee only stores their URLs and loads them at runtime; it never ships
// the files. Each URL carries a content hash, so a model has an image only
// once its URL is copied in here.

// Kind is the broad type of a device, for picking an icon.
type Kind string

const (
	KindLightBars Kind = "lightBars"
	KindTableLamp Kind = "tableLamp"
	KindFloorLamp Kind = "floorLamp"
	KindStrip     Kind = "strip"
	KindCurtain   Kind = "curtain"
	KindPanels    Kind = "panels"
)

// Product is how a model is presented: its name, its kind, and the URL of
// Govee's picture of it.
type Product struct {
	Name  string `json:"name"`
	Kind  Kind   `json:"kind"`
	Image string `json:"image"`
}

// profile is a known model's presentation, segment geometry and pieces.
type profile struct {
	product Product
	layout  Layout
	pieces  []Piece

	// beginRestarts: the device restarts streaming on every handshake, going
	// dark for a moment, so it takes one only at the start (see
	// LANController.ReassertsStream).
	beginRestarts bool

	// ringFrames: the device spreads a frame of fewer colors than segments
	// over its rows as rings, bottom to top, and draws that far faster than a
	// color per segment (see LANController.SetSegments).
	ringFrames bool
}

// Govee's picture of each model, on its image host. The file names carry a
// content hash, so they can't be derived from the model code.
const (
	imageBase = "https://d1f2504ijhdyjw.cloudfront.net/sku-img/"

	imageH6046 = imageBase + "a960773628fc86aa8c32d8ffbf493147-add_list_type_device_6046.png"
	imageH6022 = imageBase + "ec73038a45cc43a456f5badc84cfaba8-add_list_type_device_6022_8022.png"
	imageH612F = imageBase + "9015b3bec6ddb9dcfb009bf1841ce135-add_list_type_device_612f.png"
	imageH6159 = imageBase + "a78a1f97a77c1819001af702b16fc9ff-add_list_type_device_6159.png"
	imageH619A = imageBase + "9691700e3936178d7d36551d671c6771-add_list_type_device_619abcz.png"
	imageH70B1 = imageBase + "ac9835e82f017894f484f5fcc8bf905d-add_list_type_device_70b1.png"
	imageH607C = imageBase + "ec6ca3d8e99467a4ab7ff07a419fc40b-add_list_type_device_607c_807c.png"
	imageH6069 = imageBase + "2e899d352730b43afde4610eef79b016-add_list_type_device_6069_8069.png"
)

var catalog = map[string]profile{
	// H6046 gaming light bar pair: 20 native DreamView segments, 10 per bar,
	// each ordered bottom->top. Segments 0-9 = left bar, 10-19 = right bar.
	"H6046": {
		product: Product{"TV Light Bars", KindLightBars, imageH6046},
		layout:  RunsLayout(20, Run{Start: 0, Count: 10}, Run{Start: 10, Count: 10}),
		// Each bar is its half of the two-bar picture: pixels 50-79 and 89-118
		// of the 162 px wide image, padded by 3 px.
		pieces: []Piece{
			// Power bits: the Govee app switched Bar 1 off with mask 10.
			{Name: "Bar 1", Columns: []int{0}, CanLie: true, Side: SideLeft, Crop: [2]float64{47.0 / 162, 83.0 / 162}, PowerBit: 0x01, ColorSegments: []int{0, 1, 2, 3, 4}},
			{Name: "Bar 2", Columns: []int{1}, CanLie: true, Side: SideRight, Crop: [2]float64{86.0 / 162, 122.0 / 162}, PowerBit: 0x10, ColorSegments: []int{5, 6, 7, 8, 9}},
		},
	},

	// Table Lamp 2: 12 columns around a round body, 11 rows up, wired in a
	// zigzag from the bottom row. From OpenRGB's table, confirmed on a real lamp
	// with groovee layouttest (2026-11-28): the columns come out straight. Seen
	// from the front (the Govee logo; the cable is at the back), they count
	// from the back through the left side, the front, then the right: column 0
	// sits a little left of the cable, 3 on the left, 6 at the front, 9 on the
	// right, the whole ring turned about one column from square.
	"H6022": {
		product: Product{"Table Lamp 2", KindTableLamp, imageH6022},
		layout:  SerpentineLayout(12, 11, true),
		pieces:  []Piece{standing("Table Lamp 2", 12)},
		// Re-sent once a second, the handshake made it blink once a second;
		// one frame a second alone kept it streaming (2026-11-28).
		beginRestarts: true,
		// 132 colors a frame ran visibly behind the bars, at 30 frames a second
		// or 15; 12 a frame came close (2026-11-28). Other projects stream
		// Govee lamps 7-14 colors a frame for the same reason.
		ringFrames: true,
	},

	"H612F": strip(12, Product{"3m RGBIC+W Strip Light", KindStrip, imageH612F}),
	"H6159": strip(1, Product{"Strip Light", KindStrip, imageH6159}), // one color zone
	"H619A": strip(20, Product{"RGBIC Pro Strip Lights", KindStrip, imageH619A}),
	"H70B1": fixed(20, Product{"Smart Curtain Lights", KindCurtain, imageH70B1}, "Curtain Lights"),
	"H607C": fixed(174, Product{"Floor Lamp 2", KindFloorLamp, imageH607C}, "Floor Lamp 2"),
	"H6069": fixed(20, Product{"Mini Panel Lights", KindPanels, imageH6069}, "Mini Panels"), // 20-panel kit
}

// strip is a single run of n segments that can lie flat, by default below the
// screen.
func strip(n int, p Product) profile {
	return profile{product: p, layout: SingleRun(n), pieces: []Piece{
		{Name: "Strip", Columns: []int{0}, CanLie: true, Side: SideBelow, Crop: wholePicture},
	}}
}

// fixed is a single run of n segments that always stands.
func fixed(n int, p Product, name string) profile {
	return profile{product: p, layout: SingleRun(n), pieces: []Piece{standing(name, 1)}}
}

// standing is one piece of cols columns that can't lie flat, below the screen
// by default, shown with the whole device picture.
func standing(name string, cols int) Piece {
	columns := make([]int, cols)
	for c := range columns {
		columns[c] = c
	}
	return Piece{Name: name, Columns: columns, Side: SideBelow, Crop: wholePicture}
}

func normalizeModel(model string) string {
	return strings.ToUpper(strings.TrimSpace(model))
}

// ProductFor returns how a model is presented, and false if it isn't in the
// catalog.
func ProductFor(model string) (Product, bool) {
	p, ok := catalog[normalizeModel(model)]
	return p.product, ok
}

// Products returns every catalog model's presentation, keyed by model.
func Products() map[string]Product {
	out := make(map[string]Product, len(catalog))
	for model, p := range catalog {
		out[model] = p.product
	}
	return out
}

// SegmentCountFor returns a model's native segment count, or
// DefaultSegmentCount if the model is unknown.
func SegmentCountFor(model string) int {
	if p, ok := catalog[normalizeModel(model)]; ok {
		return p.layout.Segments
	}
	return DefaultSegmentCount
}

// LayoutFor returns the physical layout for a model. For unknown models it
// returns a single column of `segments` (a safe generic fallback).
func LayoutFor(model string, segments int) Layout {
	if p, ok := catalog[normalizeModel(model)]; ok {
		return p.layout
	}
	if segments <= 0 {
		segments = DefaultSegmentCount
	}
	return SingleRun(segments)
}
