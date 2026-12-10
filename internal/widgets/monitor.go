package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// sensorsURL is LibreHardwareMonitor's local web server.
const sensorsURL = "http://localhost:8085/data.json"

// Sensors are the ids the monitor card follows; an empty one is not on this PC.
type Sensors struct {
	CPUTemp, CPULoad, CPUPower string
	GPUTemp, GPULoad, GPUPower string
	RAMLoad, RAMUsed           string
}

type sensorNode struct {
	Text     string
	Type     string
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
	var walk func(sensorNode)
	walk = func(n sensorNode) {
		if sensorID.MatchString(n.SensorID) {
			all = append(all, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	// pick takes the first sensor of one of the devices and the type, preferring the given names.
	pick := func(devices []string, kind string, names ...string) string {
		for _, device := range devices {
			first := ""
			for _, name := range append(names, "") {
				for _, n := range all {
					if strings.HasPrefix(n.SensorID, device) && n.Type == kind && strings.Contains(n.Text, name) {
						if first == "" {
							first = n.SensorID
						}
						return n.SensorID
					}
				}
			}
		}
		return ""
	}
	cpu, gpu := []string{"/amdcpu/", "/intelcpu/"}, []string{"/gpu-nvidia/", "/gpu-amd/", "/gpu-intel"}
	return Sensors{
		CPUTemp: pick(cpu, "Temperature", "Tctl", "Package"), CPULoad: pick(cpu, "Load", "CPU Total"), CPUPower: pick(cpu, "Power", "Package"),
		GPUTemp: pick(gpu, "Temperature", "GPU Core"), GPULoad: pick(gpu, "Load", "GPU Core"), GPUPower: pick(gpu, "Power", "Package", "Power"),
		RAMLoad: pick([]string{"/ram/"}, "Load", "Memory"), RAMUsed: pick([]string{"/ram/"}, "Data", "Used"),
	}, nil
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
	return View{Sensors: &sensors}, nil
}

// monitorSkin draws gauges that Rainmeter reads every two seconds by itself.
func monitorSkin(card Card, view View) []byte {
	px := func(v float64) int { return int(v*card.Scale + 0.5) }
	title := card.Title
	if title == "" {
		title = view.Title
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	measure := func(name, id string) bool {
		if id == "" {
			return false
		}
		line("[%s]\nMeasure=WebParser\nURL=%s", name, sensorsURL)
		line(`RegExp=(?s)"Value":"([\d,\.]+)[^"]*","Max":"[^"]*","SensorId":"%s"`, id)
		line("StringIndex=1\nUpdateRate=2\nSubstitute=\",\":\".\"\nMinValue=0\nMaxValue=100\n")
		return true
	}
	text := func(name string, x, y, fontSize int, color, value string, extra ...string) {
		line("[%s]\nMeter=String\nX=%d\nY=%d\nFontFace=Segoe UI Variable Text\nFontSize=%d\nFontColor=%s\nAntiAlias=1\nText=%s", name, x, y, fontSize, color, value)
		for _, e := range extra {
			line("%s", e)
		}
		line("")
	}
	const width, section = 280.0, 62.0
	type gauge struct{ key, label, value, unit, load, extra, extraUnit string }
	var gauges []gauge
	se := view.Sensors
	if !slices.Contains(card.Hidden, "cpu") {
		gauges = append(gauges, gauge{"Cpu", "CPU", se.CPUTemp, "°C", se.CPULoad, se.CPUPower, "W"})
	}
	if !slices.Contains(card.Hidden, "gpu") {
		gauges = append(gauges, gauge{"Gpu", "GPU", se.GPUTemp, "°C", se.GPULoad, se.GPUPower, "W"})
	}
	if !slices.Contains(card.Hidden, "ram") {
		gauges = append(gauges, gauge{"Ram", "RAM", se.RAMLoad, "%", se.RAMLoad, se.RAMUsed, "GB"})
	}
	network := !slices.Contains(card.Hidden, "network")
	height := 40 + section*float64(len(gauges))
	if network {
		height += 30
	}

	line("; Written by WinForge. Changes here are replaced from the Widgets page.")
	line("[Rainmeter]\nUpdate=1000\nAccurateText=1\nDynamicWindowSize=1\n")
	line("; Records where the card is, for \"Keep current positions\".\n[mScript]\nMeasure=Script\nScriptFile=#CURRENTPATH#card.lua\nRows=0\n")
	line("[Back]\nMeter=Shape\nShape=Rectangle 0,0,%d,%d,%d | Fill Color 18,20,26,215 | StrokeWidth 0", px(width), px(height), px(10))
	line("Shape2=Rectangle %d,%d,%d,%d,%d | Fill Color %s | StrokeWidth 0\n", px(14), px(14), px(3), px(14), px(2), rgb(card.Accent))
	text("Title", px(24), px(11), px(11), "255,255,255,245", Sanitize(title, 30), "StringStyle=Bold")
	y := 38.0
	for _, g := range gauges {
		text(g.key+"Name", px(14), px(y), px(11), "255,255,255,245", g.label, "StringStyle=Bold")
		if measure("m"+g.key+"Value", g.value) {
			text(g.key+"Value", px(width-14), px(y-3), px(14), rgb(card.Accent), "%1 "+g.unit,
				"MeasureName=m"+g.key+"Value", "StringAlign=Right", "NumOfDecimals=1", "StringStyle=Bold")
		}
		parts, bind := []string{}, []string{}
		if g.load != "" && g.unit != "%" && measure("m"+g.key+"Load", g.load) {
			bind = append(bind, "m"+g.key+"Load")
			parts = append(parts, fmt.Sprintf("%%%d%%", len(bind)))
		}
		if measure("m"+g.key+"Extra", g.extra) {
			bind = append(bind, "m"+g.key+"Extra")
			parts = append(parts, fmt.Sprintf("%%%d %s", len(bind), g.extraUnit))
		}
		if len(bind) > 0 {
			names := []string{"MeasureName=" + bind[0], "NumOfDecimals=1"}
			if len(bind) > 1 {
				names = append(names, "MeasureName2="+bind[1])
			}
			text(g.key+"Detail", px(14), px(y+21), px(9), "255,255,255,185", strings.Join(parts, " · "), names...)
		}
		bar := "m" + g.key + "Load"
		if g.unit == "%" {
			bar = "m" + g.key + "Value"
		}
		if g.load != "" {
			line("[%sBar]\nMeter=Bar\nMeasureName=%s\nBarOrientation=Horizontal\nX=%d\nY=%d\nW=%d\nH=%d\nBarColor=%s\nSolidColor=255,255,255,28\n",
				g.key, bar, px(14), px(y+42), px(width-28), max(px(5), 3), rgb(card.Accent))
		}
		y += section
	}
	if network {
		line("[mNetIn]\nMeasure=NetIn\nInterface=Best\n\n[mNetOut]\nMeasure=NetOut\nInterface=Best\n")
		text("Down", px(14), px(y), px(10), "255,255,255,185", "▼ %1B/s", "MeasureName=mNetIn", "AutoScale=1k", "NumOfDecimals=1")
		text("Up", px(width-14), px(y), px(10), "255,255,255,185", "▲ %1B/s", "MeasureName=mNetOut", "AutoScale=1k", "NumOfDecimals=1", "StringAlign=Right")
	}
	return utf16File(b.String())
}
