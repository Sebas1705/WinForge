package widgets

import (
	"strings"
	"testing"
)

// Titles of other people's pull requests, names of containers and imported settings all end up
// in files Rainmeter runs. None of them may become a section, a variable or a new line.
func FuzzWhatACardShowsStaysText(f *testing.F) {
	for _, s := range []string{"plain", "[!Quit]", "#CURRENTPATH#", "%USERPROFILE%", "a\r\nOnRefreshAction=[x]", `https://a"][!Quit]`,
		" [Rainmeter]", "$MouseX$", "x\x00y", strings.Repeat("é", 200)} {
		f.Add(s)
	}
	plain := func(t *testing.T, s string) (sections, lines int) {
		for _, line := range strings.Split(s, "\r\n") {
			lines++
			if strings.HasPrefix(line, "[") {
				sections++
			}
		}
		return
	}
	f.Fuzz(func(t *testing.T, s string) {
		item := Item{Title: s, Detail: s, Right: s, Color: s, Open: s}
		data := decodeText(Data(View{ID: "github", Status: s, Head: s, HeadColor: s, Summary: s, Note: s, Error: s, Items: []Item{item}}))
		sections, lines := plain(t, data)
		wantSections, wantLines := plain(t, decodeText(Data(View{ID: "github", Items: []Item{{}}})))
		if sections != wantSections || lines != wantLines {
			t.Fatalf("data changed shape:\n%q", data)
		}
		for _, line := range strings.Split(data, "\r\n")[1:] {
			_, value, _ := strings.Cut(line, "=")
			if strings.ContainsAny(value, "[]#\"\r\n") || strings.Count(value, "%") > 1 {
				t.Fatalf("syntax survived: %q", line)
			}
		}

		cfg := Config{Cards: map[string]Card{"github": {Title: s, Accent: s, Filter: s}}}.Normalized()
		skin := decodeText(Skin(cfg.Cards["github"], View{ID: "github", Lang: s}))
		base := decodeText(Skin(Config{}.Normalized().Cards["github"], View{ID: "github"}))
		gotSections, gotLines := plain(t, skin)
		baseSections, baseLines := plain(t, base)
		if gotSections != baseSections || gotLines != baseLines {
			t.Fatalf("the skin changed shape with %q", s)
		}
	})
}

func FuzzImportedSettings(f *testing.F) {
	for _, s := range []string{`{"version":1}`, `{"version":1,"cards":{"disks":{"on":true,"scale":1e308,"rows":-9}}}`,
		`{"version":1,"cards":{"zz":{},"runners":{"filter":"a b;rm","x":99999999}}}`, `null`, `{`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := Parse(data)
		if err != nil {
			return
		}
		if len(c.Cards) != len(IDs) {
			t.Fatalf("cards: %v", c.Cards)
		}
		for id, card := range c.Cards {
			if card.Scale < 0.7 || card.Scale > 2 || card.Rows < 1 || card.Rows > maxRows || !filterPattern.MatchString(card.Filter) || !colorPattern.MatchString(card.Accent) {
				t.Fatalf("%s: %+v", id, card)
			}
		}
	})
}
