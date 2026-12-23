//go:build darwin && !ios && arm64

package quartz

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"slices"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/tangoui/tango/internal/nativeglyph"
	"github.com/tangoui/tango/internal/uithread"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type node struct {
	parent       string
	boundsOrigin image.Point

	owner    *renderer
	layer    objc.ID
	kind     itemKind
	key      string
	frame    image.Rectangle
	backing  image.Point
	scale    float32
	color    color.NRGBA
	runs     []nativeglyph.Run
	texts    []textPart
	used     uint64
	dirty    bool
	paints   uint64
	resource *imageResource
}
type imageResource struct {
	id   uintptr
	refs []any
	used uint64
}
type renderer struct {
	layerWrites  int
	rootSize     geom.Size
	rootScale    float32
	haveGeometry bool

	root                   objc.ID          // retained hosted root when layer is the UI thread's child
	thread                 *uithread.Thread // nil on the legacy main-thread path
	layer                  objc.ID
	scene                  *scene
	nodes, spare           []*node
	images                 map[string]*imageResource
	epoch                  uint64
	background             color.NRGBA
	haveBackground         bool
	closed                 bool
	drawErr                error
	renderCost, lastWork   time.Duration
	fallback, metricsReady bool
	frameValid             bool
	surfaces               surfaces
}

// NewPresenter attaches retained content layers to an existing hosted CALayer.
// All methods and native callbacks belong to the UI thread.
func NewPresenter(target uintptr) (paint.Renderer, func(image.Point, float32) error, error) {
	if target == 0 {
		return nil, nil, fmt.Errorf("quartz: nil target layer")
	}
	if err := loadNative(); err != nil {
		return nil, nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := nativePoolPush()
	defer nativePoolPop(pool)
	layer := objc.ID(target)
	if byte(layer.Send(sel("isKindOfClass:"), objc.ID(objc.GetClass("CALayer")))) == 0 {
		return nil, nil, fmt.Errorf("quartz: target is not a CALayer")
	}
	layer.Send(sel("retain"))
	r := &renderer{layer: layer, thread: uithread.Current(), scene: newScene(nativeglyph.CoreGraphics), images: map[string]*imageResource{}}
	done := nativeTransaction()
	defer done()
	if r.thread != nil {
		// The hosted root's frame and scale belong to the main thread, which
		// AppKit resizes; a window UI thread draws into its own child.
		r.root = layer
		child := objc.ID(objc.GetClass("CALayer")).Send(sel("new"))
		if child == 0 {
			layer.Send(sel("release"))
			return nil, nil, fmt.Errorf("quartz: cannot create content layer")
		}
		// Pin the child's top-left corner to the root's: setBounds alone would
		// centre it on the default position (0,0).
		setNativePoint(child, sel("setAnchorPoint:"), nativePoint{})
		setNativePoint(child, sel("setPosition:"), nativePoint{})
		layer.Send(sel("addSublayer:"), child)
		r.layer = child
		layer = child
	}
	layer.Send(sel("setGeometryFlipped:"), true)
	layer.Send(sel("setMasksToBounds:"), true)
	layer.Send(sel("setContents:"), uintptr(0))
	return r, r.present, nil
}

type reuseBucket struct {
	nodes []*node
	next  int
}

func (b *reuseBucket) take(epoch uint64) *node {
	for b.next < len(b.nodes) {
		n := b.nodes[b.next]
		b.next++
		if n.used != epoch {
			return n
		}
	}
	return nil
}

func (*renderer) RoundedLayerClip() bool                      { return true }
func (*renderer) SupportsLayers() bool                        { return true }
func (*renderer) SupportsLayerKind(kind paint.LayerKind) bool { return kind == paint.LayerScroll }

// Quartz replans the layer's complete visible drawing each frame, so the
// materialized window may move to a new local origin between frames.
func (*renderer) SupportsRebasedScrollLayers() bool { return true }

// MinScrollLayerDeviceArea is the smallest viewport where retained
// containers met the flat renderer's frame budget in the scroll area sweep.
func (*renderer) MinScrollLayerDeviceArea() float32 { return 480 * 480 }

func (r *renderer) Render(l *paint.List, size geom.Size, scale float32) error {
	if r.closed {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := nativePoolPush()
	defer nativePoolPop(pool)
	start := time.Now()
	defer func() { r.renderCost = time.Since(start) }()
	r.metricsReady = false
	r.frameValid = false
	r.epoch++
	r.layerWrites = 0
	r.drawErr = nil
	if err := r.scene.plan(l, size, scale); err != nil {
		return err
	}
	defer r.scene.releaseScratch()
	r.fallback = r.scene.full
	if r.planUnchanged(size) {
		r.metricsReady = true
		r.frameValid = true
		return nil
	}
	done := nativeTransaction()
	defer done()
	if err := r.apply(size); err != nil {
		return err
	}
	// Draw changed backing stores inside the same explicit transaction as
	// their geometry/content changes. Drawing after commit creates a second
	// implicit submission, adding work to every animated text frame.
	r.drawText()
	if r.drawErr != nil {
		return r.drawErr
	}
	r.metricsReady = true
	r.frameValid = true
	return nil
}

// RetainDamageFreeFrame keeps the native layers when the Runner has proved
// that the current display list changes no pixel. Resource invalidation and
// geometry changes must pass through Render. During bulk-text adaptation,
// advance the planner so it can return to independent text layers.
func (r *renderer) RetainDamageFreeFrame(size geom.Size, scale float32, background color.NRGBA) bool {
	if r.closed || !r.frameValid || !r.haveGeometry || r.rootSize != size || r.rootScale != scale ||
		r.scene.background != background || r.drawErr != nil || r.scene.bulk || r.scene.liftBackoff != 0 {
		return false
	}
	r.layerWrites, r.renderCost = 0, 0
	r.metricsReady = true
	return true
}

// The retained nodes already carry all of the planned state. In this
// case even an empty Core Animation transaction is appreciable frame work.
func (r *renderer) planUnchanged(size geom.Size) bool {
	s := r.scene
	if s.full || !r.haveGeometry || r.rootSize != size || r.rootScale != s.scale ||
		!r.haveBackground || r.background != s.background || len(r.nodes) != len(s.items) {
		return false
	}
	for i, it := range s.items {
		n := r.nodes[i]
		if n.kind != it.kind || n.key != it.key || n.parent != it.parent || n.frame != it.frame ||
			n.scale != s.scale || n.dirty || it.bulkOps != nil {
			return false
		}
		if it.kind == itemContainer && n.boundsOrigin != it.boundsOrigin ||
			it.kind == itemPatch && (r.images[it.imageKey()] == nil || n.resource != r.images[it.imageKey()]) {
			return false
		}
	}
	return true
}

func (r *renderer) apply(size geom.Size) (err error) {
	var created []*node
	defer func() {
		if err != nil {
			for _, n := range created {
				n.close()
			}
			for _, resource := range r.images {
				cgImageRelease(resource.id)
			}
			clear(r.images)
			for _, n := range r.nodes {
				if n.kind == itemPatch {
					n.key = ""
				}
			}
		}
	}()
	s := r.scene
	if !r.haveGeometry || r.rootSize != size {
		setNativeRect(r.layer, sel("setBounds:"), nativeRect{Size: nativeSize{float64(max(0, size.W)), float64(max(0, size.H))}})
		r.rootSize = size
		r.layerWrites++
	}
	if !r.haveGeometry || r.rootScale != s.scale {
		setNativeFloat(r.layer, sel("setContentsScale:"), float64(s.scale))
		r.rootScale = s.scale
		r.layerWrites++
	}
	r.haveGeometry = true
	background := s.background
	if s.full {
		background = color.NRGBA{}
	}
	if !r.haveBackground || background != r.background {
		nativeColor(r.layer, "setBackgroundColor:", background)
		r.background = background
		r.haveBackground = true
		r.layerWrites++
	}
	old := r.nodes
	next := r.spare[:0]
	layered := false
	needed := make(map[string]int, len(s.items))
	for _, it := range s.items {
		needed[it.key]++
		layered = layered || it.kind == itemContainer
	}
	buckets := make(map[string]*reuseBucket, len(old))
	for _, n := range old {
		layered = layered || n.kind == itemContainer
		b := buckets[n.key]
		if b == nil {
			b = &reuseBucket{}
			buckets[n.key] = b
		}
		b.nodes = append(b.nodes, n)
	}
	var oldChildren map[string][]*node
	var oldParents map[string]*node
	if layered {
		oldChildren, oldParents = layerChildren(old)
	}
	for i, it := range s.items {
		needed[it.key]--
		var n *node
		if i < len(old) && old[i].used != r.epoch && old[i].parent == it.parent && (old[i].key == it.key || it.kind == itemSolid && old[i].kind == itemSolid && old[i].frame == it.frame) {
			// A solid at the same place keeps its layer and is only recolored:
			// borrowing a same-colored layer from elsewhere would move it and
			// reorder the sublayers (data grids recolor cells every frame).
			n = old[i]
		} else if b := buckets[it.key]; b != nil {
			n = b.take(r.epoch)
		}
		if n == nil && it.kind != itemContainer && i < len(old) && old[i].used != r.epoch && old[i].parent == it.parent && old[i].kind == it.kind && needed[old[i].key] == 0 {
			n = old[i]
		}
		if n == nil && it.kind != itemContainer {
			for _, candidate := range old {
				if candidate.used != r.epoch && candidate.parent == it.parent && candidate.kind == it.kind && needed[candidate.key] == 0 {
					n = candidate
					break
				}
			}
		}
		if n == nil {
			n = r.newNode(it.kind)
			if n.layer == 0 {
				return fmt.Errorf("quartz: cannot allocate content layer")
			}
			created = append(created, n)
		}
		n.used = r.epoch
		n.parent = it.parent
		if err := r.update(n, it); err != nil {
			return err
		}
		next = append(next, n)
	}
	if !layered {
		if !slices.Equal(old, next) {
			r.setChildLayers(r.layer, next)
		}
	} else {
		children, parents := layerChildren(next)
		for key, parent := range parents {
			layer := r.layer
			if parent != nil {
				layer = parent.layer
			}
			if oldParents[key] == parent && slices.Equal(oldChildren[key], children[key]) {
				continue
			}
			r.setChildLayers(layer, children[key])
		}
	}
	for _, n := range old {
		if n.used != r.epoch {
			n.close()
		}
	}
	// Surfaces outlive a frame that had to fall back to a CGImage (all of
	// them still read by the window server): releasing the ring then would
	// make the next frame allocate new window-sized surfaces, and a loaded
	// machine would churn them every few frames. Only leaving bulk mode
	// releases them.
	if !r.scene.bulkMerged {
		r.surfaces.release()
		r.scene.bulkBuf = nil
	}
	// The CGImage fallback raster is kept only while fallbacks recur.
	if r.scene.bulkBuf != nil && r.scene.serial-r.scene.bulkBufUsed > bulkBufKeepFrames {
		r.scene.bulkBuf = nil
	}
	for key, resource := range r.images {
		if resource.used != r.epoch {
			cgImageRelease(resource.id)
			delete(r.images, key)
		}
	}
	r.nodes = next
	clear(old)
	r.spare = old[:0]
	return nil
}

func (r *renderer) setChildLayers(parent objc.ID, children []*node) {
	array := objc.ID(objc.GetClass("NSMutableArray")).Send(sel("arrayWithCapacity:"), uintptr(len(children)))
	for _, n := range children {
		array.Send(sel("addObject:"), n.layer)
	}
	parent.Send(sel("setSublayers:"), array)
	r.layerWrites++
}

// The flat retained order is a preorder traversal; each parent has its own
// ordered native child array.
func layerChildren(nodes []*node) (map[string][]*node, map[string]*node) {
	children := make(map[string][]*node)
	parents := map[string]*node{"": nil}
	for _, n := range nodes {
		children[n.parent] = append(children[n.parent], n)
		if n.kind == itemContainer {
			parents[n.key] = n
		}
	}
	return children, parents
}

func (r *renderer) newNode(kind itemKind) *node {
	n := &node{owner: r, kind: kind, layer: objc.ID(objc.GetClass("CALayer")).Send(sel("new"))}
	if n.layer == 0 {
		return n
	}
	if kind == itemText {
		n.layer.Send(sel("setDrawsAsynchronously:"), false)
		n.layer.Send(sel("setDelegate:"), nativeDelegate)
		nativeDrawersMu.Lock()
		nativeDrawers[n.layer] = nativeDrawer{n, r.thread}
		nativeDrawersMu.Unlock()
	}
	n.layer.Send(sel("setMasksToBounds:"), true)
	if kind == itemPatch {
		// Integer device-aligned image frames must not be filtered at a fractional
		// logical scale. Their bitmaps already contain the reference coverage.
		n.layer.Send(sel("setMinificationFilter:"), nativeNearest)
		n.layer.Send(sel("setMagnificationFilter:"), nativeNearest)
	}
	return n
}
func (r *renderer) update(n *node, it item) error {
	changed := n.key != it.key
	backing := it.frame.Size()
	if it.kind == itemText {
		backing = keepTextBacking(n.backing, backing)
	}
	geometryChanged := n.frame != it.frame || n.scale != r.scene.scale || n.backing != backing
	if geometryChanged {
		s := float64(r.scene.scale)
		setNativeRect(n.layer, sel("setFrame:"), nativeRect{nativePoint{float64(it.frame.Min.X) / s, float64(it.frame.Min.Y) / s}, nativeSize{float64(backing.X) / s, float64(backing.Y) / s}})
		r.layerWrites++
		if n.scale != r.scene.scale {
			setNativeFloat(n.layer, sel("setContentsScale:"), s)
			r.layerWrites++
		}
		n.frame, n.backing, n.scale = it.frame, backing, r.scene.scale
	}

	switch it.kind {
	case itemContainer:
		if geometryChanged || n.boundsOrigin != it.boundsOrigin {
			s := float64(r.scene.scale)
			setNativeRect(n.layer, sel("setBounds:"), nativeRect{
				nativePoint{float64(it.boundsOrigin.X) / s, float64(it.boundsOrigin.Y) / s},
				nativeSize{float64(backing.X) / s, float64(backing.Y) / s},
			})
			n.boundsOrigin = it.boundsOrigin
			r.layerWrites++
		}
	case itemSolid:
		if changed {
			nativeColor(n.layer, "setBackgroundColor:", it.color)
			n.color = it.color
			r.layerWrites++
		}
	case itemText:
		if changed {
			n.runs = cloneRuns(it.runs)
			n.texts = make([]textPart, len(it.texts))
			for i, part := range it.texts {
				n.texts[i] = part
				n.texts[i].runs = cloneRuns(part.runs)
			}
			n.color = it.color
			n.dirty = true
			n.layer.Send(sel("setNeedsDisplay"))
			r.layerWrites++
		}
	case itemPatch:
		if it.bulkOps != nil {
			if id := r.bulkSurface(it); id != 0 {
				n.layer.Send(sel("setContents:"), id)
				n.resource = nil
				r.layerWrites++
				break
			}
		}
		key := it.imageKey()
		resource := r.images[key]
		if resource == nil {
			id, err := nativeImage(r.scene.pixels(it))
			if err != nil {
				return err
			}
			resource = &imageResource{id: id, refs: append([]any(nil), it.refs...)}
			r.images[key] = resource
		}
		resource.used = r.epoch
		if n.resource != resource {
			n.layer.Send(sel("setContents:"), resource.id)
			n.resource = resource
			r.layerWrites++
		}
	}
	n.key = it.key
	return nil
}
func cloneRuns(src []nativeglyph.Run) []nativeglyph.Run {
	dst := make([]nativeglyph.Run, len(src))
	for i, run := range src {
		dst[i] = run
		dst[i].IDs = append([]uint16(nil), run.IDs...)
		dst[i].Positions = append([]geom.Point(nil), run.Positions...)
	}
	return dst
}
func (n *node) draw(ctx uintptr) {
	if ctx == 0 || n.owner == nil || n.owner.closed {
		return
	}
	n.paints++
	cgSave(ctx)
	defer cgRestore(ctx)
	// Native glyph positions are y-up. A flipped content context needs one
	// local reversal; parent layer geometry does not change glyph coordinates.
	if byte(n.layer.Send(sel("contentsAreFlipped"))) != 0 {
		cgTranslate(ctx, 0, float64(n.backing.Y)/float64(n.scale))
		cgScale(ctx, 1, -1)
	}
	cgScale(ctx, 1/float64(n.scale), 1/float64(n.scale))
	// The backing store may outlive small changes in ink dimensions. Keep its
	// top-left anchor, then clip the complete run to this frame's exact visible
	// ink rectangle. Padding must never reveal glyphs cropped by the scene clip.
	padY := n.backing.Y - n.frame.Dy()
	cgClip(ctx, nativeRect{nativePoint{0, float64(padY)}, nativeSize{float64(n.frame.Dx()), float64(n.frame.Dy())}})
	cgTranslate(ctx, 0, float64(padY))
	cgFillSpace(ctx, nativeSRGB)
	for i, fn := range cgFontFlags {
		fn(ctx, i < 5)
	}
	if len(n.texts) == 0 {
		n.drawRuns(ctx, n.runs, n.color)
	}
	for _, part := range n.texts {
		cgSave(ctx)
		cgTranslate(ctx, float64(part.frame.Min.X), float64(n.frame.Dy()-part.frame.Max.Y))
		cgClip(ctx, nativeRect{Size: nativeSize{float64(part.frame.Dx()), float64(part.frame.Dy())}})
		n.drawRuns(ctx, part.runs, part.color)
		cgRestore(ctx)
	}
	runtime.KeepAlive(n.runs)
	runtime.KeepAlive(n.texts)
}
func (n *node) drawRuns(ctx uintptr, runs []nativeglyph.Run, c color.NRGBA) {
	values := [4]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, float64(c.A) / 255}
	cgFillColor(ctx, &values[0])
	provider := n.owner.scene.provider
	for _, run := range runs {
		if provider == nil || !provider.Draw(ctx, run) {
			n.owner.drawErr = fmt.Errorf("quartz: native glyph drawing failed")
			break
		}
	}
}

func (r *renderer) drawText() {
	for _, n := range r.nodes {
		if n.kind == itemText && n.dirty {
			n.layer.Send(sel("displayIfNeeded"))
			n.dirty = false
		}
	}
}

// flushTransaction commits this thread's Core Animation transaction (a
// window UI thread has no run-loop commit like the main thread's).
// A variable for tests.
var flushTransaction = func() { objc.ID(objc.GetClass("CATransaction")).Send(sel("flush")) }

func (r *renderer) present(_ image.Point, _ float32) error {
	if r.closed {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := nativePoolPush()
	defer nativePoolPop(pool)
	if r.thread != nil {
		// Not frame work: the main-thread path commits the same transaction
		// from its run loop, outside FrameMetrics. Counting it here would
		// promote a window UI thread to Metal on frames the main-thread
		// path keeps native (uihost nativeRendererState).
		flushTransaction()
	}
	start := time.Now()

	if r.metricsReady {
		r.lastWork = r.renderCost + time.Since(start)
	} else {
		r.lastWork = 0
	}
	return r.drawErr
}

// FrameMetrics consumes completed work from the most recently rendered frame.
func (r *renderer) FrameMetrics() (time.Duration, bool) {
	if !r.metricsReady {
		return 0, false
	}
	r.metricsReady = false
	return r.lastWork, r.fallback
}
func (n *node) close() {
	if n.layer == 0 {
		return
	}
	nativeDrawersMu.Lock()
	delete(nativeDrawers, n.layer)
	nativeDrawersMu.Unlock()
	n.layer.Send(sel("setDelegate:"), objc.ID(0))
	n.layer.Send(sel("removeFromSuperlayer"))
	n.layer.Send(sel("release"))
	n.layer = 0
	n.owner = nil
	n.runs = nil
	n.texts = nil
	n.resource = nil
}
func (r *renderer) Trim() {
	if r.closed {
		return
	}
	r.frameValid = false
	r.scene.trim()
	r.surfaces.release()
	for _, resource := range r.images {
		cgImageRelease(resource.id)
	}
	clear(r.images)
	// Layer contents own the currently displayed images. Forgetting cache
	// ownership preserves those pixels until the next complete frame replaces them.
	for _, n := range r.nodes {
		n.key = ""
		n.resource = nil
	}
}
func (r *renderer) InvalidateImage(img image.Image) {
	if !r.closed {
		r.frameValid = false
		r.scene.invalidateImage(img)
	}
}
func (r *renderer) Close() error {
	if r.closed {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := nativePoolPush()
	defer nativePoolPop(pool)
	r.closed = true
	r.metricsReady = false
	for _, n := range r.nodes {
		n.close()
	}
	r.nodes = nil
	clear(r.spare)
	r.spare = nil
	for _, resource := range r.images {
		cgImageRelease(resource.id)
	}
	clear(r.images)
	r.surfaces.release()
	r.scene.bulkBuf = nil
	r.scene.releaseScratch()
	r.scene.cpu = nil
	r.layer.Send(sel("setBackgroundColor:"), uintptr(0))
	if r.root != 0 {
		r.layer.Send(sel("removeFromSuperlayer"))
		r.layer.Send(sel("release"))
		r.layer = r.root
		r.root = 0
	}
	r.layer.Send(sel("release"))
	r.layer = 0
	return nil
}
