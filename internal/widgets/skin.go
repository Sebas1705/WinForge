package widgets

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The cards keep the layout of a 220.8 wide design; some were drawn a size up.
const (
	baseWidth = 220.8
	largeCard = 230.4 / 220.8

	rgbText = "255,255,255,245"
	rgbSub  = "255,255,255,185"
	rgbDim  = "255,255,255,120"
)

// layout is how a list of rows is drawn: its style, row height and how much of a title fits.
type layout struct {
	style  string
	height float64
	chars  int
}

var mainLayout = map[string]layout{
	"github": {"mark", 25.4, 22}, "reviews": {"two", 39.1, 27}, "projects": {"dot", 26.4, 18}, "disks": {"disk", 60.6, 20},
	"runners": {"runner", 21.6, 22}, "docker": {"docker", 39.1, 18}, "ai": {"line", 25.4, 22},
}

// canvas writes meters in design units.
type canvas struct {
	b     strings.Builder
	scale float64
}

func (c *canvas) n(v float64) string {
	return strconv.FormatFloat(math.Round(v*c.scale*10)/10, 'f', -1, 64)
}

func (c *canvas) line(format string, args ...any) { fmt.Fprintf(&c.b, format+"\n", args...) }

func (c *canvas) text(name string, x, y, size, width float64, color, value string, extra ...string) {
	c.font("Segoe UI Variable Text", name, x, y, size, width, color, value, extra...)
}

// font is text in a chosen face. Rainmeter keeps the first of a repeated key, so it is written once.
func (c *canvas) font(face, name string, x, y, size, width float64, color, value string, extra ...string) {
	c.line("[%s]\nMeter=String\nX=%s\nY=%s\nFontFace=%s\nFontSize=%s\nFontColor=%s\nAntiAlias=1", name, c.n(x), c.n(y), face, c.n(size), color)
	if width > 0 {
		c.line("W=%s\nClipString=1", c.n(width))
	}
	c.line("Text=%s\nDynamicVariables=1", value)
	for _, e := range extra {
		c.line("%s", e)
	}
	c.line("")
}

// errorText wraps, because the way out of a problem is usually at its end.
func (c *canvas) errorText(x, y, width float64, value string) {
	c.font("Segoe UI Variable Text", "Error", x, y, 9.8, 0, "248,113,113,255", value,
		"W="+c.n(width), "H="+c.n(44), "ClipString=1")
}

func (c *canvas) panel(width, height float64) {
	c.line("[Back]\nMeter=Shape\nShape=Rectangle 0,0,%s,%s,%s | Fill LinearGradient Grad | StrokeWidth 1 | Stroke Color 255,255,255,46",
		c.n(width), c.n(height), c.n(17.6))
	c.line("Grad=90 | 30,30,40,222 ; 0.0 | 16,16,22,232 ; 1.0\n")
}

var labels = map[string]map[string]string{
	"en": {"github": "GitHub", "reviews": "Reviews", "projects": "Projects", "disks": "Disks", "runners": "CI runners", "docker": "Docker", "ai": "AI"},
	"es": {"github": "GitHub", "reviews": "Revisiones", "projects": "Proyectos", "disks": "Discos", "runners": "CI runners", "docker": "Docker", "ai": "IA"},
}

var headings = map[string]map[string]string{
	"en": {"github": "Recent repos", "githubMore": "Open PRs", "reviews": "To review", "projects": "Local repos", "disks": "Storage",
		"runners": "Self-hosted", "docker": "Containers", "dockerMore": "Disk usage", "ai": "Ollama", "aiMore": "Claude Code"},
	"es": {"github": "Recientes", "githubMore": "PRs abiertos", "reviews": "Por revisar", "projects": "Locales", "disks": "Almacenamiento",
		"runners": "Propios", "docker": "Contenedores", "dockerMore": "Uso de disco", "ai": "Ollama", "aiMore": "Claude Code"},
}

func translated(table map[string]map[string]string, key, lang string) string {
	if t, ok := table[lang][key]; ok {
		return t
	}
	return table["en"][key]
}

// Skin is the card's Rainmeter skin. Its content comes from data.inc through the Lua script.
func Skin(card Card, view View) []byte {
	if view.Sensors != nil || view.ID == "monitor" {
		return monitorSkin(card, view)
	}
	f := 1.0
	switch view.ID {
	case "disks", "runners", "docker":
		f = largeCard
	}
	c := &canvas{scale: card.Scale * f}
	main, ok := mainLayout[view.ID]
	if !ok {
		main = layout{"line", 25.4, 22}
	}
	rows := card.Rows
	if view.ID == "disks" {
		rows = min(max(len(view.Items), 1), card.Rows)
	}
	claudeOnly := view.ID == "ai" && card.HideOllama && !card.HideClaude
	if view.ID == "ai" && card.HideOllama {
		rows = 0
	}

	// Where everything goes, worked out first because the panel needs the height.
	top := 72.3
	summary := view.ID == "runners" || view.ID == "docker"
	if summary {
		top = 99.8
	}
	end := top + main.height*float64(rows)
	height := end + 7.8
	var note, moreHead, moreTop float64
	var moreRows int
	var more layout
	second := func(gap float64, l layout, count int) {
		moreHead, more, moreRows = end+gap, l, count
		moreTop = moreHead + 29.3
		height = moreTop + l.height*float64(count) + 7.8
	}
	switch view.ID {
	case "projects", "reviews":
		note, height = end, end+25.4
	case "github":
		second(13.8, layout{"small", 22.5, 34}, 4)
	case "ai":
		if !card.HideClaude {
			gap := 13.8
			if claudeOnly {
				gap = 43 - end // it takes the place of the section that is not there
			}
			second(gap, layout{"pair", 25.4, 24}, 2)
			note = moreTop + more.height*2 + 2
			height = note + 25.4
		}
	case "docker":
		note, height = end, end+22
		if !card.HideUsage {
			second(31.8, layout{"usage", 23.5, 24}, 3)
			height = moreTop + 46.9 + more.height*2 + 6
		}
	}

	c.line("; Written by WinForge. Changes here are replaced from the Widgets page.")
	c.line("[Rainmeter]\nUpdate=250\nAccurateText=1\nDynamicWindowSize=1\n")
	// Empty values first: data written by another version must not leave "#Error#" on the card.
	c.line("[Variables]\nOff=0\nMOff=0\nStatus=\nSummary=\nNote=\nError=\nHead=\nMHead=\nHeadCol=255,255,255,0\nMHeadCol=255,255,255,0\n@Include=#CURRENTPATH#data.inc\n")
	of := "of"
	if view.Lang == "es" {
		of = "de"
	}
	mark := 0
	if main.style == "mark" {
		mark = 1
	}
	counter := map[string]string{"github": "head", "ai": "head", "projects": "note", "reviews": "note", "docker": "note"}[view.ID]
	c.line("[mScript]\nMeasure=Script\nScriptFile=#CURRENTPATH#card.lua\nRows=%d\nMoreRows=%d\nChars=%d\nMoreChars=%d\nMark=%d\nBarWidth=%s\nBarHeight=%s\nOf=%s\nCounter=%s",
		rows, moreRows, main.chars, max(more.chars, 1), mark, c.n(198.7), c.n(5.9), of, counter)
	if containerCard(view.ID) && actionMode(card.Click) {
		stop, restart, start := "click again to stop", "click again to restart", "click again to start"
		if view.Lang == "es" {
			stop, restart, start = "pulsa otra vez para parar", "pulsa otra vez para reiniciar", "pulsa otra vez para arrancar"
		}
		c.line("Click=%s\nConfirmStop=%s\nConfirmRestart=%s\nConfirmStart=%s", card.Click, stop, restart, start)
	}
	c.line("")
	c.line("; The data file is read again once a minute.")
	c.line("[mTick]\nMeasure=Calc\nFormula=Counter %% 240\nIfCondition=mTick=239\nIfTrueAction=[!Refresh]\nDynamicVariables=1\n")
	c.panel(baseWidth, height)

	title := card.Title
	if title == "" {
		title = translated(labels, view.ID, view.Lang)
	}
	c.line("[Pill]\nMeter=Shape\nShape=Ellipse %s,%s,%s | Fill Color %s | StrokeWidth 0\n", c.n(15.4), c.n(21.6), c.n(3), rgb(card.Accent))
	c.text("Title", 22.1, 12.7, 9.8, 150, rgbSub, strings.ToUpper(Sanitize(title, 30))+"  ·  LIVE", "StringStyle=Bold")
	c.text("Status", 209.8, 12.7, 9.8, 0, rgbDim, "#Status#", "StringAlign=Right")

	headingAt := func(prefix, text string, y float64) {
		width := 125.0
		if view.ID == "disks" {
			width = 198.7 // nothing beside it
		}
		c.text(prefix+"Heading", 11, y, 13.7, width, rgbText, text, "StringStyle=Bold")
		c.text(prefix+"HeadRight", 209.8, y+2.9, 10.8, 0, "#"+prefix+"HeadCol#", "#"+prefix+"Head#", "StringAlign=Right", "StringStyle=Bold")
	}
	if !claudeOnly {
		headingAt("", translated(headings, view.ID, view.Lang), 43)
	}
	if summary {
		c.text("Summary", 11, 72.5, 9.8, 198.7, rgb(card.Accent), "#Summary#")
	}
	c.rows("", 1, rows, top, main, card.Accent)
	if note > 0 {
		c.text("Note", 11, note, 8.8, 198.7, rgbDim, "#Note#")
	}
	if moreRows > 0 {
		headingAt("M", translated(headings, view.ID+"More", view.Lang), moreHead)
		c.rows("M", 2, moreRows, moreTop, more, card.Accent)
	}
	// Last, so a problem is readable over the empty rows.
	c.errorText(11, top, 198.7, "#Error#")
	return utf16File(c.b.String())
}

// rows draws one list: its meters are empty and the script fills them.
func (c *canvas) rows(prefix string, section, count int, top float64, l layout, accent string) {
	y := top
	for i := 1; i <= count; i++ {
		h := l.height
		name := func(what string) string { return fmt.Sprintf("%s%s%d", prefix, what, i) }
		title := func(x, size, width float64, color string) { c.text(name("Name"), x, y, size, width, color, "") }
		right := func(color string) { c.text(name("Right"), 209.8, y, 10.8, 0, color, "", "StringAlign=Right") }
		detail := func(x, dy, width float64) { c.text(name("Detail"), x, y+dy, 8.8, width, rgbDim, "") }
		dot := func(dy, size float64, value string) {
			c.font("Segoe UI Symbol", name("Dot"), 11, y+dy, size, 0, "255,255,255,0", value)
		}
		switch l.style {
		case "mark":
			dot(0, 10.8, "")
			title(26.2, 10.8, 138, rgbText)
			right(rgbSub)
		case "dot":
			dot(3, 7.8, "●")
			title(23.5, 10.8, 103.5, rgbText)
			right(rgbSub)
		case "runner":
			dot(3, 7.9, "●")
			title(23.5, 10.8, 131, rgbText)
			right(rgbSub)
		case "two":
			title(11, 10.8, 158.7, rgbText)
			right(rgbSub)
			detail(11, 18.6, 198.7)
		case "disk":
			title(11, 10.8, 120, rgbText)
			right(rgbSub)
			c.line("[%s]\nMeter=Shape\nX=%s\nY=%s\nShape=Rectangle 0,0,%s,%s,%s | Fill Color 255,255,255,28 | StrokeWidth 0\nShape2=Rectangle 0,0,0,0 | StrokeWidth 0\n",
				name("Bar"), c.n(11), c.n(y+20.6), c.n(198.7), c.n(5.9), c.n(2.9))
			detail(11, 33.3, 198.7)
		case "docker":
			dot(3, 7.8, "●")
			title(23.5, 10.8, 103.5, rgbText)
			right(rgbSub)
			detail(23.5, 17.6, 186)
		case "small":
			title(11, 9.8, 198.7, rgbSub)
		case "pair":
			title(11, 10.8, 170, rgbText)
			right(rgb(accent))
		case "usage":
			title(11, 10.8, 135, rgbText)
			right(rgbSub)
			if i == 1 { // only the first line, images, says what can be reclaimed
				h = 46.9
				detail(11, 24.5, 150)
			}
		default: // line
			title(11, 10.8, 138, rgbText)
			right(rgbSub)
		}
		c.line("[%sHit%d]\nMeter=Shape\nShape=Rectangle 0,%s,%s,%s | Fill Color 0,0,0,1 | StrokeWidth 0", prefix, i, c.n(y), c.n(baseWidth), c.n(h))
		c.line(`LeftMouseUpAction=[!CommandMeasure mScript "Open(%d,%d)"]`, section, i)
		c.line(`MouseOverAction=[!CommandMeasure mScript "Hover(%d,%d)"]`, section, i)
		c.line(`MouseLeaveAction=[!CommandMeasure mScript "Hover(0,0)"]`)
		c.line(`MouseScrollUpAction=[!CommandMeasure mScript "Scroll(%d,-1)"]`, section)
		c.line(`MouseScrollDownAction=[!CommandMeasure mScript "Scroll(%d,1)"]`+"\n", section)
		y += h
	}
}

// script fills the rows, scrolls them, slides a long name under the pointer and records where the card is.
const script = `local lists, last, tick, over, step = {}, '', 0, nil, 0
local click, armed, confirm, control

local function var(name) return SKIN:GetVariable(name) or '' end

local function set(meter, option, value)
  if SKIN:GetMeter(meter) then SKIN:Bang('!SetOption', meter, option, value) end
end

local function chars(s)
  local all = {}
  for c in s:gmatch('[%z\1-\127\194-\244][\128-\191]*') do all[#all + 1] = c end
  return all
end

local function title(l, r)
  local text = var(l.prefix .. 'T' .. (l.off + r))
  if over and over.list == l and over.row == r then
    local c = chars(text)
    if #c > l.chars then
      for _, extra in ipairs({' ', ' ', '·', ' ', ' '}) do c[#c + 1] = extra end
      local out = {}
      for i = 1, l.chars do out[i] = c[(step + i - 1) % #c + 1] end
      return table.concat(out)
    end
  end
  return text
end

local function paint()
  for _, l in ipairs(lists) do
    local p = l.prefix
    local n = tonumber(var(p .. 'N')) or 0
    l.off = math.max(0, math.min(l.off, n - l.rows))
    for r = 1, l.rows do
      local i = l.off + r
      local used = i <= n
      local function value(key) return used and var(p .. key .. i) or '' end
      local color = used and var(p .. 'C' .. i) or '255,255,255,0'
      local pending = armed and armed.list == l and armed.index == i
      set(p .. 'Name' .. r, 'Text', pending and '' or title(l, r))
      set(p .. 'Right' .. r, 'Text', pending and armed.label or value('R'))
      if click and p == '' then
        set(p .. 'Right' .. r, 'FontColor', pending and '251,191,36,255' or '255,255,255,185')
      end
      set(p .. 'Detail' .. r, 'Text', value('D'))
      if l.mark then
        local mark = (color == '74,222,128,255' and '✔') or (color == '248,113,113,255' and '✘') or (color == '251,191,36,255' and '●') or '–'
        set(p .. 'Dot' .. r, 'Text', used and mark or '')
      end
      set(p .. 'Dot' .. r, 'FontColor', color)
      if SKIN:GetMeter(p .. 'Bar' .. r) then
        local w = l.bar * (tonumber(value('P')) or 0) / 100
        set(p .. 'Bar' .. r, 'Shape2', string.format('Rectangle 0,0,%.1f,%.1f,%.1f | Fill Color %s | StrokeWidth 0', w, l.thick, l.thick / 2, color))
        set(p .. 'Right' .. r, 'FontColor', color)
      end
    end
    local range = n > l.rows and ((l.off + 1) .. '-' .. (l.off + l.rows) .. ' ' .. l.of .. ' ' .. n) or ''
    local head = var(p .. 'Head')
    if l.counter == 'head' and range ~= '' then head = range end
    set(p .. 'HeadRight', 'Text', head)
    if l.counter == 'note' then
      local note = var(p .. 'Note')
      if range ~= '' then note = note ~= '' and (range .. '  ·  ' .. note) or range end
      set(p .. 'Note', 'Text', note)
    end
  end
  SKIN:Bang('!UpdateMeter', '*')
  SKIN:Bang('!Redraw')
end

function Initialize()
  lists = {}
  local mode = SELF:GetOption('Click')
  if mode == 'stop' or mode == 'restart' then
    click = mode
    confirm = {stop = SELF:GetOption('ConfirmStop'), restart = SELF:GetOption('ConfirmRestart'), start = SELF:GetOption('ConfirmStart')}
    local open = Open
    Open = function(list, row)
      if list == 1 and lists[list] then control(lists[list], row); return end
      if armed then armed = nil; paint() end
      open(list, row)
    end
  end
  local function add(prefix, rows, limit, mark, counter)
    if rows > 0 then
      lists[#lists + 1] = {prefix = prefix, rows = rows, chars = limit, mark = mark, counter = counter, off = tonumber(var(prefix .. 'Off')) or 0,
        bar = tonumber(SELF:GetOption('BarWidth')) or 0, thick = tonumber(SELF:GetOption('BarHeight')) or 0, of = SELF:GetOption('Of')}
    end
  end
  add('', tonumber(SELF:GetOption('Rows')) or 0, tonumber(SELF:GetOption('Chars')) or 22, SELF:GetOption('Mark') == '1', SELF:GetOption('Counter'))
  add('M', tonumber(SELF:GetOption('MoreRows')) or 0, tonumber(SELF:GetOption('MoreChars')) or 22, false, 'head')
end

function Update()
  tick = tick + 1
  local expired = armed and tick >= armed.untilTick
  if expired then armed = nil end
  local here = SKIN:GetX() .. ' ' .. SKIN:GetY()
  if here ~= last then
    local f = io.open(SKIN:GetVariable('CURRENTPATH') .. 'position.txt', 'w')
    if f then
      f:write(here)
      f:close()
      last = here
    end
  end
  if over then
    step = step + 1
    paint()
  elseif expired or tick % 4 == 1 then
    paint()
  end
end

function Hover(list, row)
  if armed and tick >= armed.untilTick then armed = nil end
  over, step = nil, 0
  if lists[list] then over = {list = lists[list], row = row} end
  paint()
end

function Scroll(list, by)
  armed = nil
  local l = lists[list]
  if not l then return end
  local n = tonumber(var(l.prefix .. 'N')) or 0
  l.off = math.max(0, math.min(l.off + by, n - l.rows))
  SKIN:Bang('!SetVariable', l.prefix .. 'Off', l.off)
  SKIN:Bang('!WriteKeyValue', 'Variables', l.prefix .. 'Off', l.off) -- survives the minute's refresh
  paint()
end

local function displayedRowsAreCurrent(path)
  local data = io.open(path .. 'data.inc', 'rb')
  if not data then return false end
  local header = data:read(192) or ''
  data:close()
  local revision = header:gsub('%z', ''):match('ActionRows=([0-9a-f]+)')
  return revision and revision == var('ActionRows')
end

control = function(l, row)
  local index = l.off + row
  local previous = armed
  armed = nil
  local path = SKIN:GetVariable('CURRENTPATH')
  if index <= (tonumber(var('N')) or 0) and displayedRowsAreCurrent(path) then
    if not previous or tick >= previous.untilTick then
      local mode = var('S' .. index) == '1' and 'start' or click
      armed = {list = l, index = index, untilTick = tick + 16, label = confirm[mode]}
    elseif previous.index == index then
      local f = io.open(path .. 'action.tmp', 'w')
      if f then
        local written = f:write(click .. '|1|' .. index)
        local closed = f:close()
        if written and closed and displayedRowsAreCurrent(path) then
          os.rename(path .. 'action.tmp', path .. 'action.txt')
        end
        os.remove(path .. 'action.tmp')
      end
    end
  end
  paint()
end

function Open(list, row)
  local l = lists[list]
  if not l then return end
  local target = var(l.prefix .. 'O' .. (l.off + row))
  if target ~= '' then SKIN:Bang('"' .. target .. '"') end
end
`
