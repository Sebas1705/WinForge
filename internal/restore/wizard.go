package restore

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// Wizard drives the steps of one copy and keeps their progress.
type Wizard struct {
	Copy      *Copy
	Env       Env
	Steps     []Step
	StatePath string
	State     *State
}

// NewWizard loads the progress of c. Steps are added with Register.
func NewWizard(c *Copy, e Env, statePath string) (*Wizard, error) {
	st, err := LoadState(statePath, c.SHA)
	if err != nil {
		return nil, err
	}
	return &Wizard{Copy: c, Env: e, StatePath: statePath, State: st}, nil
}

// Register adds steps, in the order the wizard shows them.
func (w *Wizard) Register(s ...Step) { w.Steps = append(w.Steps, s...) }

func (w *Wizard) step(id string) (Step, error) {
	for _, s := range w.Steps {
		if s.ID() == id {
			return s, nil
		}
	}
	return nil, fmt.Errorf("unknown step %q", id)
}

func key(step, id string) string { return step + "/" + id }

// Preview lists what a step would do, marking what is already done. An entry
// that had started when the restore stopped is not trusted: it is shown as
// blocked until the person decides.
func (w *Wizard) Preview(ctx context.Context, step string) ([]Entry, error) {
	s, err := w.step(step)
	if err != nil {
		return nil, err
	}
	entries, err := s.Preview(ctx)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		e := &entries[i]
		it := w.State.Get(key(step, e.ID))
		switch {
		case e.Done:
		case it.Status == Done:
			e.Done = true
		case it.Status == Unknown || (it.Status == Pending && !it.At.IsZero()):
			if e.Blocked == "" {
				e.Blocked = "result unknown: it was running when the restore stopped"
			}
			e.Ticked = false
		}
		if e.Done {
			e.Ticked = false
		}
	}
	return entries, nil
}

// ErrNotOffered is returned for an id the step did not offer or cannot run.
var ErrNotOffered = errors.New("that entry is not offered by this step")

// Apply runs the entries named by ids. Every outcome is saved before Apply
// returns, so a restart finds the progress.
func (w *Wizard) Apply(ctx context.Context, step string, ids []string, progress func(Outcome)) error {
	s, err := w.step(step)
	if err != nil {
		return err
	}
	entries, err := s.Preview(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		i := slices.IndexFunc(entries, func(e Entry) bool { return e.ID == id })
		if i < 0 || entries[i].Blocked != "" {
			return fmt.Errorf("%q: %w", id, ErrNotOffered)
		}
	}
	var saveErr error
	err = s.Apply(ctx, ids, func(o Outcome) {
		if e := w.State.Set(w.StatePath, key(step, o.ID), Item{Status: o.Status, Detail: o.Detail, Previous: o.Previous}); e != nil && saveErr == nil {
			saveErr = e
		}
		if progress != nil {
			progress(o)
		}
	})
	return errors.Join(err, saveErr)
}

// Record saves the outcome of an entry that something else ran, such as the
// install dialog.
func (w *Wizard) Record(step, id string, status Status, detail string) error {
	if _, err := w.step(step); err != nil {
		return err
	}
	return w.State.Set(w.StatePath, key(step, id), Item{Status: status, Detail: detail})
}
