package ui

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

func TestPaintLeafOverwrite(t *testing.T) {
	for _, mode := range []string{"bound", "legacy", "background"} {
		t.Run(mode, func(t *testing.T) {
			value := NewSignal("8")
			background := NewSignal(theme.RGBA(180, 20, 20, 1))
			scopeRuns := 0
			rig := newDamageRig(t, func(c *Context) {
				Column(c, func() {
					scopeRuns++
					switch mode {
					case "bound":
						TextOf(c, func() string { return value.Get(c) }).Layout(layout.Size(40, 24))
					case "legacy":
						Text(c, value.Get(c)).Layout(layout.Size(40, 24))
					case "background":
						Div(c, layout.Size(40, 24)).BgOf(func() theme.Color { return background.Get(c) })
					}
				})
				Comp(c, buildPaintFixedCostShell, 1000)
			}, newWin(), RunnerOptions{NoAnimations: true})
			t.Cleanup(rig.r.Close)
			rig.frame(t)
			rig.frame(t)
			scopeRuns = 0
			ops := rig.r.list.Ops
			for _, next := range []string{"9", "8"} {
				if mode == "background" {
					background.Set(theme.Color{R: next[0], G: 30, B: 200, A: 255})
				} else {
					value.Set(next)
				}
				rig.frame(t)
				r := rig.r
				if counts := r.c.paintSubtrees; counts.visited != 0 || r.c.fp.scannedCommands != 0 || r.paintBuffer.copiedCommands != 1 || r.paintBuffer.movedBytes != 0 {
					t.Fatalf("direct paint work visited=%d scanned=%d copied=%d moved=%d",
						counts.visited, r.c.fp.scannedCommands, r.paintBuffer.copiedCommands, r.paintBuffer.movedBytes)
				}
				if &r.list.Ops[0] != &ops[0] || len(r.lastDirty) != 1 || r.lastDirty[0].Dx() >= 200 {
					t.Fatalf("retained list changed storage or damage is not local: %v", r.lastDirty)
				}
				reference := paint.NewCPU()
				if err := reference.Render(r.List(), geom.Size{W: 400, H: 300}, 1); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(reference.Image().Pix, r.cpu.Image().Pix) {
					t.Fatal("local presentation pixels differ from full replay")
				}
			}
			wantRuns := 0
			if mode == "legacy" {
				wantRuns = 2
			}
			if scopeRuns != wantRuns {
				t.Fatalf("scope ran %d times, want %d", scopeRuns, wantRuns)
			}
			before := append([]byte(nil), rig.r.cpu.Image().Pix...)
			rig.r.Invalidate()
			rig.frame(t)
			if !bytes.Equal(before, rig.r.cpu.Image().Pix) {
				t.Fatal("continued full rebuild differs from previous direct updates")
			}
		})
	}
}

func TestPaintLeafMatchesFullFrame(t *testing.T) {
	for _, scene := range []string{"backdrop blur", "parent opacity", "parent translation", "parent scale", "two leaf updates then ordinary frame"} {
		t.Run(scene, func(t *testing.T) {
			value := NewSignal("8888")
			page := func(c *Context) {
				parent := StackBox(c, func() {
					TextOf(c, func() string { return value.Get(c) }).Layout(layout.Size(100, 32))
					if scene == "backdrop blur" {
						Div(c, layout.Size(100, 32)).Bg(theme.RGBA(225, 230, 248, 0.35)).blur = 4
					}
				}, layout.Size(100, 32))
				switch scene {
				case "parent opacity":
					parent.Opacity(0.55)
				case "parent translation":
					parent.Transform(geom.Translate(20, 12))
				case "parent scale":
					parent.Transform(geom.Translate(20, 12).Mul(geom.Scale(1.25, 1.25)))
				}
			}
			makeRig := func() *damageRig {
				g := newDamageRig(t, page, newWin(), RunnerOptions{NoAnimations: true})
				t.Cleanup(g.r.Close)
				g.frame(t)
				g.frame(t)
				return g
			}
			direct, full := makeRig(), makeRig()
			compare := func(stage string) {
				t.Helper()
				full.r.Invalidate()
				full.frame(t)
				if !bytes.Equal(full.r.cpu.Image().Pix, direct.r.cpu.Image().Pix) {
					t.Fatalf("%s differs from a full rebuild", stage)
				}
			}
			compare("initial frame")
			initial := bytes.Clone(direct.r.cpu.Image().Pix)
			for _, next := range []string{"7", "999"} {
				value.Set(next)
				direct.frame(t)
				visited := direct.r.c.paintSubtrees.visited
				switch scene {
				case "backdrop blur", "parent translation", "parent scale":
					if visited == 0 {
						t.Fatal("expected traversal for backdrop blur or transform")
					}
				default:
					if visited != 0 || direct.r.paintBuffer.overwrites != 1 {
						t.Fatal("expected direct leaf painting")
					}
				}
				compare("update to " + next)
			}
			if bytes.Equal(initial, direct.r.cpu.Image().Pix) {
				t.Fatal("updates left the image unchanged")
			}
			if scene == "two leaf updates then ordinary frame" {
				// Without a pending signal this frame runs the normal pipeline.
				direct.frame(t)
				if direct.r.c.paintSubtrees.visited == 0 {
					t.Fatal("expected an ordinary frame after the leaf updates")
				}
				compare("ordinary frame")
			}
		})
	}
}
