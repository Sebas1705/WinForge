package appconfig

import "encoding/json"

// Sizes of the launcher window and of its icons.
const (
	SizeSmall  = "small"
	SizeMedium = "medium"
	SizeLarge  = "large"
)

// LayoutSettings is how the launcher window looks. The zero value is the default layout.
type LayoutSettings struct {
	Window     string `json:"window"`
	Icons      string `json:"icons"`
	Columns    int    `json:"columns"` // 0 means as many as fit
	HideNames  bool   `json:"hideNames"`
	HideFooter bool   `json:"hideFooter"`
}

// UnmarshalJSON drops a damaged layout instead of making the whole settings file unreadable.
func (l *LayoutSettings) UnmarshalJSON(b []byte) error {
	type plain LayoutSettings
	var p plain
	if json.Unmarshal(b, &p) != nil {
		p = plain{}
	}
	*l = LayoutSettings(p)
	return nil
}

// Normalized replaces unknown values with the defaults.
func (l LayoutSettings) Normalized() LayoutSettings {
	l.Window, l.Icons = knownSize(l.Window), knownSize(l.Icons)
	if l.Columns < 3 || l.Columns > 10 {
		l.Columns = 0
	}
	return l
}

func knownSize(s string) string {
	if s == SizeMedium || s == SizeLarge {
		return s
	}
	return SizeSmall
}
