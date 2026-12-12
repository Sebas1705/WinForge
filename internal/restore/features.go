package restore

import (
	"context"
)

// FeaturesStep is step 7: Windows optional features (WSL, Hyper-V, ...). They
// change the system image and need administrator rights, so they are enabled
// in one DISM call and only when the person asks.
type FeaturesStep struct {
	c     *Copy
	e     Env
	state func() (map[string]int, error)
}

// NewFeaturesStep lists the features of the copy's inventory. state returns the
// InstallState of every feature on this PC: 1 enabled, 2 disabled, 3 absent.
func NewFeaturesStep(c *Copy, e Env, state func() (map[string]int, error)) *FeaturesStep {
	return &FeaturesStep{c: c, e: e, state: state}
}

// ID implements Step.
func (s *FeaturesStep) ID() string { return "features" }

// Preview implements Step.
func (s *FeaturesStep) Preview(ctx context.Context) ([]Entry, error) {
	out := []Entry{}
	if s.c.Inventory == nil || len(s.c.Inventory.Features) == 0 {
		return out, nil
	}
	states, err := s.state()
	for _, name := range s.c.Inventory.Features {
		e := Entry{ID: name, Title: name, Risk: "admin"}
		switch {
		case !ValidFeatureName(name):
			e.ID, e.Title, e.Risk, e.Blocked = "refused/"+shorten(name), "refused feature", "", "refused: invalid name"
		case err != nil:
			e.Blocked = "could not read the features of this PC"
		default:
			switch states[name] {
			case 1:
				e.Done = true
			case 2:
				e.Ticked = true
			default:
				e.Blocked = "not available on this Windows"
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// Apply implements Step. Without administrator rights nothing runs.
func (s *FeaturesStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	if s.e.Elevated == nil || !s.e.Elevated() {
		return ErrNeedsAdmin
	}
	dism, ok := s.e.Find("dism")
	if !ok {
		return errString("dism was not found in the Windows folder")
	}
	offered := map[string]bool{}
	if s.c.Inventory != nil {
		for _, n := range s.c.Inventory.Features {
			offered[n] = true
		}
	}
	args := []string{"/online", "/enable-feature"}
	var run []string
	for _, id := range ids {
		if !offered[id] || !ValidFeatureName(id) {
			progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
			continue
		}
		args = append(args, "/featurename:"+id)
		run = append(run, id)
	}
	if len(run) == 0 {
		return nil
	}
	args = append(args, "/norestart")
	for _, id := range run {
		progress(Outcome{ID: id, Status: Pending})
	}
	_, err := s.e.Run(ctx, dism, args...)
	restart := false
	if err != nil {
		if exitCode(err) != 3010 && exitCode(err) != 0 { // 3010: done, restart to finish
			for _, id := range run {
				progress(Outcome{ID: id, Status: Failed, Detail: errLine(err)})
			}
			return nil
		}
		restart = true
	}
	detail := "enabled; a restart may be needed to finish"
	if restart {
		detail = "enabled; restart Windows to finish"
	}
	for _, id := range run {
		progress(Outcome{ID: id, Status: Done, Detail: detail})
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }
