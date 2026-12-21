package ui

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
)

type fieldTestForm struct {
	Name, Fruit string
	Age         int
	Open        bool
	Tags        []string
	Inner       struct{ Name string }
}

func fieldTestName(s *fieldTestForm) *string { return &s.Name }
func fieldTestAge(s *fieldTestForm) *int     { return &s.Age }

func TestFieldIdentity(t *testing.T) {
	form := NewSignal(fieldTestForm{})
	name := Field(form, fieldTestName)
	if Field(form, func(s *fieldTestForm) *string { return &s.Name }) != name {
		t.Fatal("same field returned a different signal")
	}
	inner := Field(form, func(s *fieldTestForm) *string { return &s.Inner.Name })
	if inner == name {
		t.Fatal("distinct fields share a signal")
	}
	inner.Set("nested")
	if form.Peek().Inner.Name != "nested" || name.Peek() != "" {
		t.Fatal("nested field write changed the wrong field")
	}
}

func TestFieldReadWrite(t *testing.T) {
	form := NewSignal(fieldTestForm{Age: 30})
	name := Field(form, fieldTestName)
	name.Set("x")
	if got := form.Peek(); got.Name != "x" || got.Age != 30 {
		t.Fatalf("form after field write: %+v", got)
	}
	form.Set(fieldTestForm{Name: "y", Age: 20})
	if got := name.Peek(); got != "y" {
		t.Fatalf("field after parent write = %q, want y", got)
	}
	name.Update(func(s string) string { return s + "!" })
	if got := form.Peek().Name; got != "y!" {
		t.Fatalf("form after field update = %q, want y!", got)
	}
}

func TestFieldConcurrentUpdates(t *testing.T) {
	type counters struct{ A, B int }
	parent := NewSignal(counters{})
	field := func(s *counters) *int { return &s.A }
	a := Field(parent, field)
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 100 {
			a.Update(func(v int) int { return v + 1 })
		}
	})
	wg.Go(func() {
		for range 100 {
			if Field(parent, field) != a {
				t.Error("same field returned a different signal")
			}
			parent.Update(func(v counters) counters { v.B++; return v })
		}
	})
	wg.Wait()
	if got := parent.Peek(); got != (counters{100, 100}) {
		t.Fatalf("lost updates: %+v", got)
	}
}

func TestFieldNotifiesOnlyOnFieldChange(t *testing.T) {
	form := NewSignal(fieldTestForm{Name: "old", Age: 20})
	name, age := Field(form, fieldTestName), Field(form, fieldTestAge)
	var nameRuns, ageRuns int
	d := NewDriver(func(c *Context) {
		Scope(c, "name", func() { nameRuns++; Text(c, name.Get(c)) })
		Scope(c, "age", func() { ageRuns++; Text(c, fmt.Sprint(age.Get(c))) })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	form.Update(func(s fieldTestForm) fieldTestForm { s.Name = "new"; return s })
	d.Frame()
	if nameRuns != 2 || ageRuns != 1 {
		t.Fatalf("name ran %d times, age ran %d times, want 2 and 1", nameRuns, ageRuns)
	}
	if _, ok := d.FindText("new"); !ok {
		t.Fatal("name scope did not show the updated value")
	}
}

func TestFieldHelperUpdateThenApply(t *testing.T) {
	form := NewSignal(fieldTestForm{Fruit: "apple"})
	fruit := Field(form, func(s *fieldTestForm) *string { return &s.Fruit })
	options := []Option{{Value: "apple", Label: "Apple"}, {Value: "pear", Label: "Pear"}}
	var rendered, applied int
	var appliedFruit string
	d := NewDriver(func(c *Context) {
		Scope(c, "fruit", func() {
			rendered++
			Text(c, fruit.Get(c))
			Select(c, fruit, options).A11yLabel("Fruit")
		})
	}, DriverOptions{Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	update := func(next string, apply func()) {
		form.Update(func(s fieldTestForm) fieldTestForm { s.Fruit = next; return s })
		apply()
	}
	update("pear", func() { applied++; appliedFruit = form.Peek().Fruit })
	d.Frame()
	if got := mustNode(t, d, a11y.RoleCombobox, "Fruit").Value; got != "Pear" {
		t.Fatalf("selected label = %q, want Pear", got)
	}
	if _, ok := d.FindText("pear"); !ok {
		t.Fatal("application preview did not show the updated fruit")
	}
	if rendered != 2 || applied != 1 || appliedFruit != "pear" {
		t.Fatalf("rendered=%d applied=%d appliedFruit=%q", rendered, applied, appliedFruit)
	}
}

func TestFieldSharedOpenFlag(t *testing.T) {
	form := NewSignal(fieldTestForm{Open: true})
	open := Field(form, func(s *fieldTestForm) *bool { return &s.Open })
	d := NewDriver(func(c *Context) {
		if open.Get(c) {
			Text(c, "application modal mark")
		}
		Modal(c, open, "Dialog").Body(func() { Text(c, "dialog body") })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Settle()
	d.Key(input.KeyEscape, 0)
	if form.Peek().Open || open.Peek() {
		t.Fatal("closing the modal did not clear the shared flag")
	}
	for _, label := range []string{"application modal mark", "dialog body"} {
		if _, ok := d.FindText(label); ok {
			t.Fatalf("%q remained visible in the close frame", label)
		}
	}
}

func TestFieldUncomparable(t *testing.T) {
	form := NewSignal(fieldTestForm{Tags: []string{"tag"}})
	tags := Field(form, func(s *fieldTestForm) *[]string { return &s.Tags })
	runs := 0
	d := NewDriver(func(c *Context) {
		runs++
		Text(c, strings.Join(tags.Get(c), ","))
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	form.Update(func(s fieldTestForm) fieldTestForm { s.Age++; return s })
	d.Frame()
	if runs != 2 {
		t.Fatalf("slice reader ran %d times, want 2", runs)
	}
}

func TestFieldPanicsOutsideStruct(t *testing.T) {
	form := NewSignal(fieldTestForm{})
	external := "elsewhere"
	defer func() {
		if message := fmt.Sprint(recover()); !strings.Contains(message, "fieldTestForm") {
			t.Fatalf("panic = %q, want the parent type name", message)
		}
	}()
	Field(form, func(*fieldTestForm) *string { return &external })
}

func TestFieldComponentEdits(t *testing.T) {
	form := NewSignal(fieldTestForm{Fruit: "apple"})
	options := []Option{{Value: "apple", Label: "Apple"}, {Value: "pear", Label: "Pear"}}
	d := NewDriver(func(c *Context) {
		Input(c, Field(form, fieldTestName)).A11yLabel("Name")
		Checkbox(c, "Enabled", Field(form, func(s *fieldTestForm) *bool { return &s.Open }))
		Select(c, Field(form, func(s *fieldTestForm) *string { return &s.Fruit }), options).A11yLabel("Fruit")
	}, DriverOptions{Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	name := mustNode(t, d, a11y.RoleTextbox, "Name")
	d.Click(rectOfID(t, d, ID(name.ID)).Center())
	d.Type("x")
	if err := d.ClickLabel("Enabled"); err != nil {
		t.Fatal(err)
	}
	if err := d.A11yPerform(a11y.RoleCombobox, "Fruit", a11y.SetValue, "pear"); err != nil {
		t.Fatal(err)
	}
	if got := form.Peek(); got.Name != "x" || !got.Open || got.Fruit != "pear" {
		t.Fatalf("component edits did not reach parent: %+v", got)
	}
}
