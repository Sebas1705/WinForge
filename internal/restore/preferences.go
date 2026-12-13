package restore

import (
	"context"
	"encoding/hex"

	"github.com/Sebas1705/WinForge/internal/pccopy"
	"github.com/Sebas1705/WinForge/internal/privacy"
)

// PreferencesStep writes the Windows preferences of the copy. Only the values of
// the fixed list are offered, and nothing is ever deleted.
type PreferencesStep struct {
	c   *Copy
	e   Env
	sys privacy.System
}

// NewPreferencesStep lists the preferences of the copy's inventory against the
// current user's registry.
func NewPreferencesStep(c *Copy, e Env, sys privacy.System) *PreferencesStep {
	return &PreferencesStep{c: c, e: e, sys: sys}
}

// ID implements Step.
func (s *PreferencesStep) ID() string { return "preferences" }

// prefWrite is a preference of the copy, checked and ready to write.
type prefWrite struct {
	def   pccopy.PrefDef
	value string // as PrefDef.Parse reads it back
	typ   uint32
	data  []byte
}

// offered are the preferences of the copy that are in the list and hold a value
// it allows, in the order of the copy.
func (s *PreferencesStep) offered() []prefWrite {
	if s.c.Inventory == nil {
		return nil
	}
	defs := map[string]pccopy.PrefDef{}
	for _, d := range pccopy.Preferences() {
		defs[d.ID] = d
	}
	var out []prefWrite
	for _, p := range s.c.Inventory.Preferences {
		d, known := defs[p.ID]
		if !known {
			continue
		}
		typ, data, ok := d.Encode(p.Value)
		if !ok {
			continue
		}
		value, _ := d.Parse(privacy.Value{Exists: true, Type: typ, Data: data})
		out = append(out, prefWrite{d, value, typ, data})
		delete(defs, p.ID) // offered once
	}
	return out
}

// held is what this PC holds, as text that can be put back by hand.
func held(d pccopy.PrefDef, v privacy.Value) string {
	if value, ok := d.Parse(v); ok {
		return value
	}
	if v.Exists {
		return "0x" + hex.EncodeToString(v.Data)
	}
	return ""
}

// Preview implements Step.
func (s *PreferencesStep) Preview(context.Context) ([]Entry, error) {
	out := []Entry{}
	for _, p := range s.offered() {
		e := Entry{ID: p.def.ID, Title: p.def.ID, Detail: p.def.Name + " = " + p.value}
		cur, err := s.sys.Get(p.def.Path, p.def.Name)
		current, ok := p.def.Parse(cur)
		switch {
		case err != nil:
			e.Blocked = "could not read this preference on this PC"
		case ok && current == p.value:
			e.Done = true
		default:
			e.Ticked, e.Previous = true, held(p.def, cur)
		}
		out = append(out, e)
	}
	return out, nil
}

// Apply implements Step. A value Windows refuses fails alone.
func (s *PreferencesStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	offered := map[string]prefWrite{}
	for _, p := range s.offered() {
		offered[p.def.ID] = p
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p, ok := offered[id]
		if !ok {
			progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
			continue
		}
		cur, err := s.sys.Get(p.def.Path, p.def.Name)
		if err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
			continue
		}
		prev := held(p.def, cur)
		// The old value is saved before it is replaced.
		progress(Outcome{ID: id, Status: Pending, Previous: prev})
		if err := s.sys.Set(p.def.Path, p.def.Name, p.typ, p.data); err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error(), Previous: prev})
			continue
		}
		progress(Outcome{ID: id, Status: Done, Detail: "sign out to see it", Previous: prev})
	}
	return nil
}
