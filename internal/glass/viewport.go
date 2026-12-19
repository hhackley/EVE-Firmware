package glass

import "image"

// Viewport describes immutable, vertically arranged content over a stationary
// View. Bands use logical pixel coordinates before scrolling. Painting and hits
// share the same bounds. Band keys are comparable and cover pixels and actions.
type Viewport struct {
	Bounds      image.Rectangle
	BandHeight  int
	Bands       int
	MaxOffset   int
	key         func(int) any
	identity    func(int) any
	paint       func(*View, int)
	Overlays    []ViewportOverlay
	Placeholder *ViewportTile // optional while visible bands are being prepared
}

// ViewportOverlay is a stationary patch with optional scroll-dependent visibility.
type ViewportOverlay struct {
	*ViewportTile
	From, Through int
}

func (o ViewportOverlay) Visible(offset int) bool {
	return offset >= o.From && offset <= o.Through
}

type ViewportTile struct {
	*image.RGBA
	targets []target
}

// Hit translates the same tile used for drawing and clips its hit rectangles.
func (t *ViewportTile) Hit(pt image.Point, clip image.Rectangle, offset int) (string, image.Rectangle) {
	shift := image.Pt(0, -offset)
	for _, hit := range t.targets {
		r := hit.Rectangle.Add(shift).Intersect(clip)
		if pt.In(r) {
			return hit.action, r
		}
	}
	return "", image.Rectangle{}
}

func (v *Viewport) BandBounds(index int) image.Rectangle {
	y := v.Bounds.Min.Y + index*v.BandHeight
	return image.Rect(v.Bounds.Min.X, y, v.Bounds.Max.X, y+v.BandHeight)
}

func (v *Viewport) BandKey(index int) any { return v.key(index) }

// BandIdentity covers the displayed items and actions independently of late
// arriving artwork. Equal identities allow an older tile to stay visible
// during preparation of its replacement.
func (v *Viewport) BandIdentity(index int) any { return v.identity(index) }

func (v *Viewport) VisibleBands(offset int) (first, end int) {
	return min(v.Bands, offset/v.BandHeight), min(v.Bands, (offset+v.Bounds.Dy()+v.BandHeight-1)/v.BandHeight)
}

func viewportTile(bounds image.Rectangle, paint func(*View)) *ViewportTile {
	v := &View{canvas: canvas{image.NewRGBA(bounds)}}
	paint(v)
	return &ViewportTile{v.RGBA, v.targets}
}

func (v *View) Viewport() *Viewport { return v.viewport }
