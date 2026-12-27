package play

import "samuelks.com/wmf"

const (
	// maxClipRects limits the work done for a clip built from many exclusions.
	maxClipRects = 1 << 14
	// maxSavedRects limits the memory for the clips of saved states.
	maxSavedRects = 1 << 18
	// maxFrameRects limits the size of a region that can be framed. The work
	// grows with its square.
	maxFrameRects = 1 << 10
)

// Rect is an area with sides along the axes.
type Rect struct {
	Min, Max Point
}

// Clip is the area that can be drawn on. It is not changed after it is passed to
// a [Device].
type Clip struct {
	Rects []Rect // empty when nothing can be drawn
}

// box returns the smallest single rectangle around a clip, as a clip.
func (c *Clip) box() *Clip {
	if len(c.Rects) == 0 {
		return c
	}
	var b bounds
	for _, r := range c.Rects {
		b.include(r)
	}
	return &Clip{Rects: []Rect{{b.min, b.max}}}
}

func (r Rect) empty() bool { return r.Min.X >= r.Max.X || r.Min.Y >= r.Max.Y }

func (r Rect) intersect(o Rect) Rect {
	return Rect{
		Min: Point{max(r.Min.X, o.Min.X), max(r.Min.Y, o.Min.Y)},
		Max: Point{min(r.Max.X, o.Max.X), min(r.Max.Y, o.Max.Y)},
	}
}

func (r Rect) expand(x, y float64) Rect {
	return Rect{Min: Point{r.Min.X - x, r.Min.Y - y}, Max: Point{r.Max.X + x, r.Max.Y + y}}
}

func rectFrom(a, b Point) Rect {
	return Rect{Min: Point{min(a.X, b.X), min(a.Y, b.Y)}, Max: Point{max(a.X, b.X), max(a.Y, b.Y)}}
}

func (m Matrix) applyRect(r Rect) Rect { return rectFrom(m.Apply(r.Min), m.Apply(r.Max)) }

// intersectRects returns the parts of rects that are inside r.
func intersectRects(rects []Rect, r Rect) []Rect {
	var out []Rect
	for _, a := range rects {
		if a = a.intersect(r); !a.empty() {
			out = append(out, a)
		}
	}
	return out
}

// subtractRect returns the parts of rects that are outside r.
func subtractRect(rects []Rect, r Rect) []Rect {
	var out []Rect
	for _, a := range rects {
		in := a.intersect(r)
		if in.empty() {
			out = append(out, a)
			continue
		}
		for _, part := range []Rect{
			{a.Min, Point{a.Max.X, in.Min.Y}},                     // above
			{Point{a.Min.X, in.Max.Y}, a.Max},                     // below
			{Point{a.Min.X, in.Min.Y}, Point{in.Min.X, in.Max.Y}}, // left
			{Point{in.Max.X, in.Min.Y}, Point{a.Max.X, in.Max.Y}}, // right
		} {
			if !part.empty() {
				out = append(out, part)
			}
		}
	}
	return out
}

// regionRects returns a region in logical units.
func regionRects(r wmf.Region) []Rect {
	var out []Rect
	for _, s := range r.Scans {
		for _, span := range s.Spans {
			rect := rectFrom(toPoint(wmf.Point{X: span.Left, Y: s.Top}), toPoint(wmf.Point{X: span.Right, Y: s.Bottom}))
			if !rect.empty() {
				out = append(out, rect)
			}
		}
	}
	return out
}

// frameRects returns the parts of a region that are within the given distances
// of its edge. The results overlap.
func frameRects(region []Rect, width, height float64) []Rect {
	if len(region) == 0 {
		return nil
	}
	box := region[0]
	for _, r := range region {
		box = Rect{
			Min: Point{min(box.Min.X, r.Min.X), min(box.Min.Y, r.Min.Y)},
			Max: Point{max(box.Max.X, r.Max.X), max(box.Max.Y, r.Max.Y)},
		}
	}
	outside := []Rect{box.expand(width+1, height+1)}
	for _, r := range region {
		outside = subtractRect(outside, r)
	}
	var out []Rect
	for _, r := range outside {
		out = append(out, intersectRects(region, r.expand(width, height))...)
	}
	return out
}

func (p *player) region(i uint16) ([]Rect, bool) {
	r, ok := p.objects.get(i).(wmf.Region)
	return regionRects(r), ok
}

// rectsPath returns the union of rects in logical units, for the nonzero rule.
func (p *player) rectsPath(rects []Rect) *Path {
	m := p.transform()
	var path Path
	for _, r := range rects {
		path.addRect(m.applyRect(r))
	}
	return &path
}

func (p *player) frameRegion(rec wmf.FrameRegion) {
	b, ok := p.objects.get(rec.Brush).(brush)
	region, isRegion := p.region(rec.Region)
	if !ok || !isRegion {
		return
	}
	if len(region) > maxFrameRects {
		p.unsupported("frame of a complex region")
		return
	}
	width, height := abs16(rec.Width), abs16(rec.Height)
	p.fill(p.rectsPath(frameRects(region, width, height)), FillNonZero, b, p.state.rop)
}

func (p *player) setClip(c *Clip) {
	p.state.clip = c
	p.dev.SetClip(c)
}

func (p *player) selectClipRegion(i uint16) {
	region, ok := p.region(i)
	if !ok {
		// Zero removes the clip, although it is also a valid slot.
		if i == 0 {
			p.setClip(nil)
		}
		return
	}
	m := p.transform()
	for j := range region {
		region[j] = m.applyRect(region[j])
	}
	p.setClip(&Clip{Rects: region})
}

// clipRects returns the clip, or an area that covers any picture.
func (p *player) clipRects() []Rect {
	if p.state.clip == nil {
		const far = 1e9
		return []Rect{{Point{-far, -far}, Point{far, far}}}
	}
	return p.state.clip.Rects
}

func (p *player) outputRect(r wmf.Rect) Rect {
	return p.transform().applyRect(Rect{Point{float64(r.Left), float64(r.Top)}, Point{float64(r.Right), float64(r.Bottom)}})
}

func (p *player) excludeClip(r wmf.Rect) {
	rects := subtractRect(p.clipRects(), p.outputRect(r))
	if len(rects) > maxClipRects {
		p.unsupported("complex clip")
		return
	}
	p.setClip(&Clip{Rects: rects})
}

func (p *player) offsetClip(x, y int16) {
	if p.state.clip == nil {
		return
	}
	m := p.transform()
	from, to := m.Apply(Point{}), m.Apply(Point{float64(x), float64(y)})
	move := Matrix{A: 1, D: 1, E: to.X - from.X, F: to.Y - from.Y}
	rects := make([]Rect, len(p.state.clip.Rects))
	for i, r := range p.state.clip.Rects {
		rects[i] = move.applyRect(r)
	}
	p.setClip(&Clip{Rects: rects})
}
