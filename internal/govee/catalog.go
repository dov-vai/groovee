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

// profile is a known model's presentation and segment geometry.
type profile struct {
	product  Product
	segments int
	bars     []Bar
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
		product:  Product{"TV Light Bars", KindLightBars, imageH6046},
		segments: 20,
		bars:     []Bar{{Start: 0, Count: 10}, {Start: 10, Count: 10}},
	},

	// Table Lamp 2: a 12-wide grid of 11 rows, numbered from the bottom row
	// with each row running opposite to the one below (serpentine). Layout
	// can't describe a grid yet, so it's one run for now: effects that fill
	// bottom to top rise row by row, zigzagging within each row.
	"H6022": linear(132, Product{"Table Lamp 2", KindTableLamp, imageH6022}),

	"H612F": linear(12, Product{"3m RGBIC+W Strip Light", KindStrip, imageH612F}),
	"H6159": linear(1, Product{"Strip Light", KindStrip, imageH6159}), // one color zone
	"H619A": linear(20, Product{"RGBIC Pro Strip Lights", KindStrip, imageH619A}),
	"H70B1": linear(20, Product{"Smart Curtain Lights", KindCurtain, imageH70B1}),
	"H607C": linear(174, Product{"Floor Lamp 2", KindFloorLamp, imageH607C}),
	"H6069": linear(20, Product{"Mini Panel Lights", KindPanels, imageH6069}), // 20-panel kit
}

// linear is a single run of n segments.
func linear(n int, p Product) profile {
	return profile{product: p, segments: n, bars: []Bar{{Start: 0, Count: n}}}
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
		return p.segments
	}
	return DefaultSegmentCount
}

// LayoutFor returns the physical layout for a model. For unknown models it
// returns a single bar spanning `segments` (a safe generic fallback).
func LayoutFor(model string, segments int) Layout {
	if p, ok := catalog[normalizeModel(model)]; ok {
		return Layout{Segments: p.segments, Bars: p.bars}
	}
	if segments <= 0 {
		segments = DefaultSegmentCount
	}
	return Layout{Segments: segments, Bars: []Bar{{Start: 0, Count: segments}}}
}
