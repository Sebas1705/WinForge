package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// sensorsURL is LibreHardwareMonitor's local web server.
const sensorsURL = "http://localhost:8085/data.json"

// Sensors are the ids the monitor card follows; an empty one is not on this PC.
type Sensors struct {
	CPUTemp, CPULoad, CPUPower string
	GPUTemp, GPULoad, GPUPower string
	RAMLoad, RAMUsed           string
	CPUName, GPUName, Host     string
	RAMTotal                   int // gigabytes
}

type sensorNode struct {
	Text     string
	Type     string
	Value    string
	SensorID string `json:"SensorId"`
	Children []sensorNode
}

var sensorID = regexp.MustCompile(`^/[a-z0-9/_-]+$`)

func findSensors(data []byte) (Sensors, error) {
	var root sensorNode
	if err := json.Unmarshal(data, &root); err != nil {
		return Sensors{}, err
	}
	var all []sensorNode
	names, values := map[string]string{}, map[string]float64{}
	// A sensor sits two levels under its device: device, kind of sensor, sensor.
	var walk func(n sensorNode, parent, grandparent string)
	walk = func(n sensorNode, parent, grandparent string) {
		if sensorID.MatchString(n.SensorID) {
			all = append(all, n)
			names[n.SensorID] = grandparent
			number, _, _ := strings.Cut(strings.ReplaceAll(n.Value, ",", "."), " ")
			values[n.SensorID], _ = strconv.ParseFloat(number, 64)
		}
		for _, c := range n.Children {
			walk(c, n.Text, parent)
		}
	}
	walk(root, "", "")
	// pick takes the first sensor of one of the devices and the type, preferring the given names.
	pick := func(devices []string, kind string, names ...string) string {
		for _, device := range devices {
			for _, name := range append(names, "") {
				for _, n := range all {
					if strings.HasPrefix(n.SensorID, device) && n.Type == kind && strings.Contains(n.Text, name) {
						return n.SensorID
					}
				}
			}
		}
		return ""
	}
	cpu, gpu := []string{"/amdcpu/", "/intelcpu/"}, []string{"/gpu-nvidia/", "/gpu-amd/", "/gpu-intel"}
	found := Sensors{
		CPUTemp: pick(cpu, "Temperature", "Tctl", "Package"), CPULoad: pick(cpu, "Load", "CPU Total"), CPUPower: pick(cpu, "Power", "Package"),
		GPUTemp: pick(gpu, "Temperature", "GPU Core"), GPULoad: pick(gpu, "Load", "GPU Core"), GPUPower: pick(gpu, "Power", "Package", "Power"),
		RAMLoad: pick([]string{"/ram/"}, "Load", "Memory"), RAMUsed: pick([]string{"/ram/"}, "Data", "Used"),
	}
	short := strings.NewReplacer("AMD ", "", "NVIDIA GeForce ", "", "NVIDIA ", "", "Intel Core ", "", " 16-Core Processor", "",
		" 12-Core Processor", "", " 8-Core Processor", "", " 6-Core Processor", "")
	found.CPUName, found.GPUName = short.Replace(names[found.CPULoad]), short.Replace(names[found.GPULoad])
	available := pick([]string{"/ram/"}, "Data", "Available")
	found.RAMTotal = int(math.Ceil(values[found.RAMUsed] + values[available])) // part of the memory is reserved
	return found, nil
}

func (s Sources) monitor(ctx context.Context, lang string) (View, error) {
	data, err := s.Get(ctx, sensorsURL)
	if err != nil {
		return View{}, errors.New(word(lang, "noSensors"))
	}
	sensors, err := findSensors(data)
	if err != nil {
		return View{}, err
	}
	if s.Host != nil {
		sensors.Host = s.Host()
	}
	return View{Sensors: &sensors}, nil
}

// monitorSkin draws gauges that Rainmeter reads every second by itself.
func monitorSkin(card Card, view View) []byte {
	c := &canvas{scale: card.Scale}
	se := view.Sensors
	if se == nil {
		se = &Sensors{}
	}
	measure := func(name, id string) bool {
		if id == "" {
			return false
		}
		c.line("[%s]\nMeasure=WebParser\nURL=%s", name, sensorsURL)
		c.line(`RegExp=(?s)"Value":"([\d,\.]+)[^"]*","Max":"[^"]*","SensorId":"%s"`, id)
		c.line("StringIndex=1\nUpdateRate=2\nSubstitute=\",\":\".\"\n")
		return true
	}
	const width, section, inner = 230.0, 66.0, 198.0
	type gauge struct{ key, label, device, value, unit, load, extra, color string }
	var gauges []gauge
	if !slices.Contains(card.Hidden, "cpu") {
		gauges = append(gauges, gauge{"Cpu", "CPU", se.CPUName, se.CPUTemp, "°C", se.CPULoad, se.CPUPower, "96,165,250,255"})
	}
	if !slices.Contains(card.Hidden, "gpu") {
		gauges = append(gauges, gauge{"Gpu", "GPU", se.GPUName, se.GPUTemp, "°C", se.GPULoad, se.GPUPower, "74,222,128,255"})
	}
	if !slices.Contains(card.Hidden, "ram") {
		gauges = append(gauges, gauge{"Ram", "RAM", "", se.RAMLoad, "%", se.RAMLoad, se.RAMUsed, "192,132,252,255"})
	}
	network := !slices.Contains(card.Hidden, "network")
	top := 40.0
	if view.Error != "" {
		gauges, top = nil, 96 // the gauges give way to the problem; the network does not need them
	}
	height := top + 2 + section*float64(len(gauges))
	if network {
		height += 60
	}

	c.line("; Written by WinForge. Changes here are replaced from the Widgets page.")
	c.line("[Rainmeter]\nUpdate=1000\nAccurateText=1\nDynamicWindowSize=1\n")
	c.line("; Records where the card is, for \"Keep current positions\".\n[mScript]\nMeasure=Script\nScriptFile=#CURRENTPATH#card.lua\nRows=0\n")
	c.panel(width, height)
	title := card.Title
	if title == "" {
		title = se.Host
	}
	if title == "" {
		title = view.Title
	}
	c.text("Title", 16, 14, 9, 198, rgbSub, strings.ToUpper(Sanitize(title, 30))+"  ·  LIVE", "StringStyle=Bold")
	if view.Error != "" {
		c.errorText(16, 40, 198, Sanitize(view.Error, 60))
	}
	y := top
	for _, g := range gauges {
		c.text(g.key+"Name", 16, y, 12, 0, rgbText, g.label, "StringStyle=Bold")
		if measure("m"+g.key+"Value", g.value) {
			c.text(g.key+"Value", 214, y-2, 15, 0, g.color, "%1 "+g.unit,
				"MeasureName=m"+g.key+"Value", "StringAlign=Right", "NumOfDecimals=0", "StringStyle=Bold")
		}
		var parts, bind []string
		add := func(name, id, unit string) {
			if measure(name, id) {
				bind = append(bind, name)
				parts = append(parts, fmt.Sprintf("%%%d%s", len(bind), unit))
			}
		}
		if g.device != "" {
			parts = append(parts, Sanitize(g.device, 28))
		}
		bar, decimals := "m"+g.key+"Load", "NumOfDecimals=0"
		if g.unit == "%" {
			bar, decimals = "m"+g.key+"Value", "NumOfDecimals=1"
			add("m"+g.key+"Extra", g.extra, " "+fmt.Sprintf(word(view.Lang, "ramOf"), se.RAMTotal))
		} else {
			add("m"+g.key+"Load", g.load, "%")
			add("m"+g.key+"Extra", g.extra, " W")
		}
		if len(bind) > 0 {
			names := []string{"MeasureName=" + bind[0], decimals}
			if len(bind) > 1 {
				names = append(names, "MeasureName2="+bind[1])
			}
			c.text(g.key+"Detail", 16, y+22, 9, 0, rgbSub, strings.Join(parts, "  ·  "), names...)
		}
		if g.load != "" {
			c.line("[%sBar]\nMeter=Shape\nX=%s\nY=%s\nShape=Rectangle 0,0,%s,%s,%s | Fill Color 255,255,255,28 | StrokeWidth 0", g.key, c.n(16), c.n(y+42), c.n(inner), c.n(6), c.n(3))
			c.line("Shape2=Rectangle 0,0,(%s*Clamp([%s],0,100)/100),%s,%s | Fill Color %s | StrokeWidth 0\nDynamicVariables=1\n", c.n(inner), bar, c.n(6), c.n(3), g.color)
		}
		y += section
	}
	if network {
		c.line("[mNetIn]\nMeasure=NetIn\nInterface=Best\n\n[mNetOut]\nMeasure=NetOut\nInterface=Best\n")
		c.text("NetName", 16, y, 12, 0, rgbText, word(view.Lang, "network"), "StringStyle=Bold")
		c.text("NetDown", 16, y+24, 10, 0, "251,146,60,255", "▼  %1B/s", "MeasureName=mNetIn", "AutoScale=1", "NumOfDecimals=1")
		c.text("NetUp", 214, y+24, 10, 0, rgbSub, "▲  %1B/s", "MeasureName=mNetOut", "StringAlign=Right", "AutoScale=1", "NumOfDecimals=1")
	}
	return utf16File(c.b.String())
}
