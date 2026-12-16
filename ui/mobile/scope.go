package mobile

import (
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/internal/scopewake"
)

type buildContext struct {
	provider *providerStack
	frames   []providerFrame
	arena    *arena
	areas    []ui.ID
	form     *formStack
	fields   formStack
}

func init() {
	scopewake.Capture = func(context any) any {
		provider, _ := scopewake.ExistingBox(context, uint64(keyProvider)).(*providerStack)
		touch, _ := scopewake.ExistingBox(context, uint64(keyArena)).(*arena)
		form, _ := scopewake.ExistingBox(context, uint64(keyForm)).(*formStack)
		var saved buildContext
		if provider != nil && len(provider.frames) != 0 {
			saved.provider, saved.frames = provider, slices.Clone(provider.frames)
		}
		if touch != nil && len(touch.stack) != 0 {
			saved.arena, saved.areas = touch, slices.Clone(touch.stack)
		}
		if form != nil && (len(form.items) != 0 || len(form.vertical) != 0) {
			saved.form = form
			saved.fields = formStack{vertical: slices.Clone(form.vertical), items: slices.Clone(form.items)}
		}
		if saved.provider == nil && saved.arena == nil && saved.form == nil {
			return nil
		}
		return saved
	}
	scopewake.Restore = func(snapshot any) func() {
		saved, ok := snapshot.(buildContext)
		if !ok {
			return func() {}
		}
		var frames []providerFrame
		var areas []ui.ID
		var form formStack
		if saved.provider != nil {
			frames, saved.provider.frames = saved.provider.frames, slices.Clone(saved.frames)
		}
		if saved.arena != nil {
			areas, saved.arena.stack = saved.arena.stack, slices.Clone(saved.areas)
		}
		if saved.form != nil {
			form = *saved.form
			*saved.form = formStack{vertical: slices.Clone(saved.fields.vertical), items: slices.Clone(saved.fields.items)}
		}
		return func() {
			if saved.provider != nil {
				saved.provider.frames = frames
			}
			if saved.arena != nil {
				saved.arena.stack = areas
			}
			if saved.form != nil {
				*saved.form = form
			}
		}
	}
}
