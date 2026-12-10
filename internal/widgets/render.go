package widgets

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Item is one row of a card.
type Item struct {
	Title  string
	Detail string
	Right  string
	Color  string // "#rrggbb" of the row's dot; empty hides it
	Open   string // folder or https address opened on click
}

// View is what a card shows now.
type View struct {
	Title   string // the card's own title
	Status  string
	Summary string
	Items   []Item
	Sensors *Sensors // set for the monitor card, whose skin reads them itself
}

// Sanitize removes what Rainmeter would read as syntax and cuts the text to max characters.
func Sanitize(s string, max int) string {
	// Rainmeter expands %NAME%, which needs two percent signs: a lone one is just text.
	variables := strings.Count(s, "%") > 1
	s = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(`[]#"`, r) || r == '%' && variables:
			return -1
		case unicode.IsControl(r) || r == '\u2028' || r == '\u2029':
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}

// openTarget keeps a click action only when it is an existing folder or an https address
// that Rainmeter takes literally.
func openTarget(s string) string {
	if s == "" || strings.ContainsAny(s, "[]#%\"\r\n") {
		return ""
	}
	if strings.HasPrefix(s, "https://") {
		return s
	}
	if filepath.IsAbs(s) && !strings.HasPrefix(s, `\\`) {
		if info, err := os.Stat(s); err == nil && info.IsDir() {
			return s
		}
	}
	return ""
}

// utf16File encodes text the way Rainmeter reads non-ASCII files.
func utf16File(s string) []byte {
	units := utf16.Encode([]rune("\ufeff" + strings.ReplaceAll(s, "\n", "\r\n")))
	out := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[2*i:], u)
	}
	return out
}

func rgb(color string) string {
	if !colorPattern.MatchString(color) {
		return "255,255,255,0"
	}
	v, _ := strconv.ParseUint(color[1:], 16, 32)
	return fmt.Sprintf("%d,%d,%d,255", v>>16&255, v>>8&255, v&255)
}

// Data is the file a card reads its values from.
func Data(view View) []byte {
	var b strings.Builder
	set := func(key, value string) { fmt.Fprintf(&b, "%s=%s\n", key, value) }
	b.WriteString("[Variables]\n")
	set("Status", Sanitize(view.Status, 20))
	set("Summary", Sanitize(view.Summary, 60))
	n := min(len(view.Items), maxList)
	set("N", strconv.Itoa(n))
	for i, item := range view.Items[:n] {
		k := strconv.Itoa(i + 1)
		set("T"+k, Sanitize(item.Title, 34))
		set("D"+k, Sanitize(item.Detail, 44))
		set("R"+k, Sanitize(item.Right, 16))
		set("C"+k, rgb(item.Color))
		set("O"+k, openTarget(item.Open))
	}
	return utf16File(b.String())
}

// Skin is the card's Rainmeter skin. Its content comes from data.inc through the Lua script.
func Skin(card Card, view View) []byte {
	if view.Sensors != nil {
		return monitorSkin(card, view)
	}
	px := func(v float64) int { return int(v*card.Scale + 0.5) }
	title := card.Title
	if title == "" {
		title = view.Title
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	text := func(name string, x, y, size, width int, color, value string, extra ...string) {
		line("[%s]", name)
		line("Meter=String\nX=%d\nY=%d\nFontFace=Segoe UI Variable Text\nFontSize=%d\nFontColor=%s\nAntiAlias=1", x, y, size, color)
		if width > 0 {
			line("W=%d\nClipString=1", width)
		}
		line("Text=%s\nDynamicVariables=1", value)
		for _, e := range extra {
			line("%s", e)
		}
		line("")
	}

	const width, rowHeight, top = 280.0, 40.0, 66.0
	height := px(top + rowHeight*float64(card.Rows) + 8)
	line("; Written by WinForge. Changes here are replaced from the Widgets page.")
	line("[Rainmeter]\nUpdate=1000\nAccurateText=1\nDynamicWindowSize=1\n")
	line("[Variables]\nOff=0\n@Include=#CURRENTPATH#data.inc\n")
	line("[mScript]\nMeasure=Script\nScriptFile=#CURRENTPATH#card.lua\nRows=%d\n", card.Rows)
	line("; The data file is read again once a minute.")
	line("[mTick]\nMeasure=Calc\nFormula=Counter %% 60\nIfCondition=mTick=59\nIfTrueAction=[!Refresh]\n")
	line("[Back]\nMeter=Shape\nShape=Rectangle 0,0,%d,%d,%d | Fill Color 18,20,26,215 | StrokeWidth 0", px(width), height, px(10))
	line("Shape2=Rectangle %d,%d,%d,%d,%d | Fill Color %s | StrokeWidth 0\n", px(14), px(14), px(3), px(14), px(2), rgb(card.Accent))
	text("Title", px(24), px(11), px(11), px(170), "255,255,255,245", Sanitize(title, 30), "StringStyle=Bold")
	text("Status", px(width-14), px(12), px(10), 0, "255,255,255,150", "#Status#", "StringAlign=Right")
	text("Summary", px(14), px(38), px(10), px(width-28), "255,255,255,185", "#Summary#")
	for i := 1; i <= card.Rows; i++ {
		y := top + rowHeight*float64(i-1)
		line("[Dot%d]\nMeter=Shape\nShape=Ellipse %d,%d,%d | Fill Color 255,255,255,0 | StrokeWidth 0\n", i, px(17), px(y+9), max(px(3), 2))
		text(fmt.Sprintf("Name%d", i), px(27), px(y), px(11), px(160), "255,255,255,245", "")
		text(fmt.Sprintf("Right%d", i), px(width-14), px(y), px(10), 0, "255,255,255,185", "", "StringAlign=Right")
		text(fmt.Sprintf("Detail%d", i), px(27), px(y+19), px(9), px(width-41), "255,255,255,140", "")
		line("[Hit%d]\nMeter=Shape\nShape=Rectangle 0,%d,%d,%d | Fill Color 0,0,0,1 | StrokeWidth 0", i, px(y), px(width), px(rowHeight))
		line(`LeftMouseUpAction=[!CommandMeasure mScript "Open(%d)"]`, i)
		line(`MouseScrollUpAction=[!CommandMeasure mScript "Scroll(-1)"]`)
		line(`MouseScrollDownAction=[!CommandMeasure mScript "Scroll(1)"]` + "\n")
	}
	return utf16File(b.String())
}

// script fills the rows, scrolls them and records where the card is.
const script = `local rows, last = 0, ''

local function var(name) return SKIN:GetVariable(name) or '' end

local function set(meter, option, value)
  SKIN:Bang('!SetOption', meter, option, value)
end

local function paint()
  local n, off = tonumber(var('N')) or 0, tonumber(var('Off')) or 0
  off = math.max(0, math.min(off, n - rows))
  for r = 1, rows do
    local i = off + r
    local used = i <= n
    set('Name' .. r, 'Text', used and var('T' .. i) or '')
    set('Right' .. r, 'Text', used and var('R' .. i) or '')
    set('Detail' .. r, 'Text', used and var('D' .. i) or '')
    local color = used and var('C' .. i) or '255,255,255,0'
    local shape = SKIN:GetMeter('Dot' .. r):GetOption('Shape')
    set('Dot' .. r, 'Shape', (shape:gsub('Fill Color [%d,]+', 'Fill Color ' .. color)))
  end
  SKIN:Bang('!UpdateMeter', '*')
  SKIN:Bang('!Redraw')
end

function Initialize()
  rows = tonumber(SELF:GetOption('Rows')) or 0
end

function Update()
  local here = SKIN:GetX() .. ' ' .. SKIN:GetY()
  if here ~= last then
    local f = io.open(SKIN:GetVariable('CURRENTPATH') .. 'position.txt', 'w')
    if f then
      f:write(here)
      f:close()
      last = here
    end
  end
  paint()
end

function Scroll(step)
  local n, off = tonumber(var('N')) or 0, tonumber(var('Off')) or 0
  off = math.max(0, math.min(off + step, n - rows))
  SKIN:Bang('!SetVariable', 'Off', off)
  SKIN:Bang('!WriteKeyValue', 'Variables', 'Off', off) -- survives the minute's refresh
  paint()
end

function Open(r)
  local target = var('O' .. ((tonumber(var('Off')) or 0) + r))
  if target ~= '' then SKIN:Bang('"' .. target .. '"') end
end
`
