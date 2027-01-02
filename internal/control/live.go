// SPDX-License-Identifier: GPL-3.0-or-later

package control

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// The types of the operations that came with the web page. docs/web-api.md is their
// contract. A nil pointer is a value that the bench does not know.

// Live is the whole light at one moment: GET /api/v1/live and the state of every message
// of the page's stream.
type Live struct {
	Session  string   `json:"session"`
	Instance string   `json:"instance"`
	Target   string   `json:"target"`
	Backend  string   `json:"backend"`
	Commit   string   `json:"commit"`
	T        int64    `json:"t"`
	Phase    string   `json:"phase"`
	Mode     string   `json:"mode"`
	Paused   bool     `json:"paused"`
	Speed    float64  `json:"speed"`
	Rate     *float64 `json:"rate"`
	LagUs    int64    `json:"lag_us"`
	// Switching is the other light that is being prepared, SwitchError why the last switch failed.
	Switching   *Switching   `json:"switching"`
	SwitchError *SwitchError `json:"switch_error"`
	// BehindUs is how far real time has run ahead of the sim in total: the backend was slower
	// than the speed asked for. The simulation misses nothing by it.
	BehindUs int64        `json:"behind_us"`
	Boots    int          `json:"boots"`
	LastEnd  *End         `json:"last_end"`
	Tailcap  string       `json:"tailcap"`
	Button   LiveButton   `json:"button"`
	Firmware LiveFirmware `json:"firmware"`
	Light    LiveLight    `json:"light"`
	Heat     LiveHeat     `json:"heat"`
	Cell     *LiveCell    `json:"cell"`
	Aux      *LiveAux     `json:"aux"`
	Aux1     *string      `json:"aux1"`
	Clicks   []Click      `json:"clicks"`
	Marks    []Mark       `json:"marks"`
}

// LiveButton is the button as the light has it.
type LiveButton struct {
	Down   bool  `json:"down"`
	SinceT int64 `json:"since_t"`
}

// LiveFirmware is what the firmware says about itself.
type LiveFirmware struct {
	State *string  `json:"state"`
	Level *float64 `json:"level"`
	VoltV *float64 `json:"volts_v"`
	TempC *float64 `json:"temp_c"`
	Sleep *float64 `json:"sleep"`
	// UI is simple or advanced, as the EEPROM has it.
	UI *string `json:"ui"`
}

// LiveLight is the light output and the LED current.
type LiveLight struct {
	Lumens     *float64           `json:"lumens"`
	LumensPeak *float64           `json:"lumens_peak"`
	ILedA      *float64           `json:"i_led_a"`
	ILedCmdA   *float64           `json:"i_led_cmd_a"`
	Channels   map[string]float64 `json:"channels"`
	// LEDs has one entry per LED type of the light; today there is one.
	LEDs []LiveLED `json:"leds"`
}

// LiveLED is what the LEDs of one type carry, against what is known of them.
type LiveLED struct {
	Model    string   `json:"model"`
	Name     string   `json:"name"`
	Tier     string   `json:"tier"`
	Count    int      `json:"count"`
	Channels []string `json:"channels"`
	// PerLEDA is the largest mean current of one of them.
	PerLEDA float64 `json:"per_led_a"`
	// Range is where it lies: datasheet, tested or beyond.
	Range string `json:"range"`
	// OverRated is nil when no rated current is known.
	RatedA    *float64 `json:"rated_a"`
	OverRated *bool    `json:"over_rated"`
}

// LiveHeat are the temperatures.
type LiveHeat struct {
	HeadC    *float64 `json:"head_c"`
	DriverC  *float64 `json:"driver_c"`
	SensorC  *float64 `json:"sensor_c"`
	AmbientC *float64 `json:"ambient_c"`
	// SensorOffsetC is the error of the sensor that the instance simulates.
	SensorOffsetC *float64 `json:"sensor_offset_c"`
}

// LiveCell is the cell.
type LiveCell struct {
	ID    string   `json:"id"`
	SOC   *float64 `json:"soc"`
	VoltV *float64 `json:"volts_v"`
	IA    *float64 `json:"i_a"`
}

// LiveAux are the RGB aux LEDs: off, low or high, or the duties of the timer.
type LiveAux struct {
	R   string      `json:"r"`
	G   string      `json:"g"`
	B   string      `json:"b"`
	PWM *[3]float64 `json:"pwm"`
}

// Click is one button sequence in click notation.
type Click struct {
	N       int64  `json:"n"`
	Seq     string `json:"seq"`
	T       int64  `json:"t"`
	EndT    int64  `json:"end_t"`
	Open    bool   `json:"open"`
	Powered bool   `json:"powered"`
}

// Mark is an event for the scope.
type Mark struct {
	N    int64  `json:"n"`
	T    int64  `json:"t"`
	K    string `json:"k"`
	Text string `json:"text"`
}

// SampleUs is the distance of two samples in sim time.
const SampleUs = 20_000

// Columns are the columns of a Sample.
var Columns = []string{"t", "lumens", "head_c", "driver_c", "cell_v", "cell_a", "led_a", "level", "button"}

// Indexes into Sample.V.
const (
	ColLumens = iota
	ColHead
	ColDriver
	ColCellV
	ColCellA
	ColLedA
	ColLevel
	ColButton
	NCols
)

// Sample is one row of the scope; NaN is a value that is not known.
type Sample struct {
	T int64
	V [NCols]float32
}

// MarshalJSON writes the row as an array in the order of Columns.
func (s Sample) MarshalJSON() ([]byte, error) {
	b := append(make([]byte, 0, 80), '[')
	b = strconv.AppendInt(b, s.T, 10)
	for _, v := range s.V {
		b = append(b, ',')
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			b = append(b, "null"...)
		} else {
			b = append(b, events.FormatV(float64(v))...)
		}
	}
	return append(b, ']'), nil
}

// UnmarshalJSON reads what MarshalJSON writes.
func (s *Sample) UnmarshalJSON(raw []byte) error {
	var row []*float64
	if err := json.Unmarshal(raw, &row); err != nil {
		return err
	}
	if len(row) != len(Columns) || row[0] == nil {
		return fmt.Errorf("a sample needs %d columns", len(Columns))
	}
	s.T = int64(*row[0])
	for i, v := range row[1:] {
		s.V[i] = float32(math.NaN())
		if v != nil {
			s.V[i] = float32(*v)
		}
	}
	return nil
}

// Bounds of a history request.
const (
	HistoryUs     = 3600 * 1_000_000
	DefaultWindow = 60.0
	DefaultPoints = 2000
	MinPoints     = 10
	MaxPoints     = 20_000
)

// HistoryRequest is the query of GET /api/v1/history.
type HistoryRequest struct {
	WindowS float64
	Points  int
}

// Validate answers invalid_argument outside the bounds.
func (r HistoryRequest) Validate() error {
	if !(r.WindowS > 0 && r.WindowS <= HistoryUs/1e6) {
		return apperr.Failed("invalid_argument", fmt.Sprintf("the window must be above 0 and at most %d s, got %g s", int64(HistoryUs/1_000_000), r.WindowS),
			map[string]any{"window_s": strconv.FormatFloat(r.WindowS, 'g', -1, 64)})
	}
	if r.Points < MinPoints || r.Points > MaxPoints {
		return apperr.Failed("invalid_argument", fmt.Sprintf("points must be %d to %d, got %d", MinPoints, MaxPoints, r.Points),
			map[string]any{"points": r.Points})
	}
	return nil
}

// Path is the request path (for Client).
func (r HistoryRequest) Path() string {
	return fmt.Sprintf("/api/v1/history?window_s=%s&points=%d", strconv.FormatFloat(r.WindowS, 'f', -1, 64), r.Points)
}

// HistoryResult is the recent past for the scope.
type HistoryResult struct {
	Session  string   `json:"session"`
	T        int64    `json:"t"`
	SampleUs int64    `json:"sample_us"`
	Columns  []string `json:"columns"`
	Samples  []Sample `json:"samples"`
	Marks    []Mark   `json:"marks"`
}

// EndPowerCut is the End reason of a firmware that lost its power: an open tailcap or a
// cell swap.
const EndPowerCut = "power_cut"

// Tailcap positions.
const (
	TailcapOpen   = "open"
	TailcapClosed = "closed"
)

// TailcapRequest is the body of POST /api/v1/tailcap.
type TailcapRequest struct {
	Closed *bool `json:"closed"`
}

// Validate insists on the one key.
func (r TailcapRequest) Validate() error {
	if r.Closed == nil {
		return apperr.Failed("invalid_argument", `the tailcap needs {"closed": true} or {"closed": false}`, nil)
	}
	return nil
}

// TailcapResult is the tailcap after the request.
type TailcapResult struct {
	T       int64  `json:"t"`
	Tailcap string `json:"tailcap"`
}

// CellRequest is the body of POST /api/v1/cell: the same type without Battery, a full
// one without SOC.
type CellRequest struct {
	Battery string   `json:"battery,omitempty"`
	SOC     *float64 `json:"soc,omitempty"`
}

// Validate checks the state of charge; the driver checks the cell.
func (r CellRequest) Validate() error {
	if s := r.SOC; s != nil && !(*s >= 0 && *s <= 1) {
		return apperr.Failed("value_out_of_range", fmt.Sprintf("soc=%g is out of range (0 to 1)", *s),
			map[string]any{"ch": "soc", "v": strconv.FormatFloat(*s, 'g', -1, 64), "min": 0, "max": 1})
	}
	return nil
}

// CellResult is the cell after the swap.
type CellResult struct {
	T       int64   `json:"t"`
	Battery string  `json:"battery"`
	SOC     float64 `json:"soc"`
	Tailcap string  `json:"tailcap"`
}

// Bounds of the real-time factor.
const (
	MinSpeed = 0.01
	MaxSpeed = 1000.0
)

// SpeedRequest is the body of POST /api/v1/speed.
type SpeedRequest struct {
	Speed float64 `json:"speed"`
}

// Validate answers invalid_argument outside MinSpeed to MaxSpeed.
func (r SpeedRequest) Validate() error {
	if !(r.Speed >= MinSpeed && r.Speed <= MaxSpeed) {
		return apperr.Failed("invalid_argument", fmt.Sprintf("the speed must be between %g and %g, got %g", MinSpeed, MaxSpeed, r.Speed),
			map[string]any{"speed": strconv.FormatFloat(r.Speed, 'g', -1, 64)})
	}
	return nil
}

// TimeResult is how time runs after pause, resume or speed.
type TimeResult struct {
	T      int64   `json:"t"`
	Paused bool    `json:"paused"`
	Speed  float64 `json:"speed"`
}

// LightRequest is the body of POST /api/v1/light: another light, or without Target the
// same light with another LED.
type LightRequest struct {
	Target string `json:"target,omitempty"`
	LED    string `json:"led,omitempty"` // without it the light's own
}

// Validate insists on one of them.
func (r LightRequest) Validate() error {
	if r.Target == "" && r.LED == "" {
		return apperr.Failed("invalid_argument", `the light needs {"target": "..."}, one of the catalog's lights, or {"led": "..."}, one of its leds`, nil)
	}
	return nil
}

// Switching is a switch under way; Phase is SwitchBuilding or SwitchStarting.
type Switching struct {
	Target string `json:"target"`
	LED    string `json:"led,omitempty"` // when one was asked for
	Phase  string `json:"phase"`
}

// Phases of a switch.
const (
	SwitchBuilding = "building" // the old light goes on
	SwitchStarting = "starting" // the old light has ended
)

// SwitchError is a switch that failed; the old light is there still, or again.
type SwitchError struct {
	Target  string         `json:"target"`
	LED     string         `json:"led,omitempty"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Detail  map[string]any `json:"detail,omitempty"` // as in the error of the request
}

// LightResult says that the instance goes on with another light: this run ends after the
// reply, the next one has a new session.
type LightResult struct {
	Target string `json:"target"`
	// Light and LEDName are names for people.
	Light   string `json:"light"`
	LED     string `json:"led"`
	LEDName string `json:"led_name"`
	Tier    string `json:"tier"`
	T       int64  `json:"t"` // where this run ends
}

// Catalog is what there is to choose from.
type Catalog struct {
	Light *CatalogLight `json:"light"`
	// LEDs are those that fit the running light, its own one first.
	LEDs       []CatalogLEDType `json:"leds"`
	Cells      []CatalogCell    `json:"cells"`
	Lights     []CatalogOther   `json:"lights"`
	Recordings []RecordingInfo  `json:"recordings"`
}

// CatalogLight describes the running light.
type CatalogLight struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Target string     `json:"target"`
	LED    CatalogLED `json:"led"`
	// LEDs has one entry per LED type of the light; today there is one, for all channels.
	LEDs     []CatalogLEDs    `json:"leds"`
	Channels []CatalogChannel `json:"channels"`
	Aux      *CatalogPlace    `json:"aux"`
	Aux1     *CatalogPlace    `json:"aux1"`
	// FreshUI is the UI that the firmware starts with on a blank EEPROM.
	FreshUI  *string          `json:"fresh_ui"`
	Lumens   CatalogLumens    `json:"lumens"`
	Measured *CatalogMeasured `json:"measured"`
}

// CatalogLumens says what the absolute light of the model rests on. The recordings know it in
// percent only, so it is an estimate for every light; Basis is for people, nil when the light
// model does not say.
type CatalogLumens struct {
	Estimate bool    `json:"estimate"`
	Basis    *string `json:"basis"`
}

// CatalogMeasured is what the recordings say about the one light they were taken from.
type CatalogMeasured struct {
	SensorOffsetC float64 `json:"sensor_offset_c"`
	Source        string  `json:"source"`
}

// The firmware's two user interfaces.
const (
	UISimple   = "simple"
	UIAdvanced = "advanced"
)

// UIName names the UI.
func UIName(simple bool) *string {
	s := UIAdvanced
	if simple {
		s = UISimple
	}
	return &s
}

// CatalogLED is the LED model and how many the light has.
type CatalogLED struct {
	Model string `json:"model"`
	Count int    `json:"count"`
}

// CatalogLEDs are the LEDs of one type and the channels that feed them.
type CatalogLEDs struct {
	Model    string   `json:"model"`
	Count    int      `json:"count"`
	Channels []string `json:"channels"`
}

// CatalogLEDType is an LED that fits the running light.
type CatalogLEDType struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Maker string `json:"maker"`
	// HouseBrand: Maker sells it under its own brand; who makes it is not known.
	HouseBrand bool   `json:"house_brand"`
	Type       string `json:"type"`
	// Tier of the light with this LED, and the sentence that explains it.
	Tier     string  `json:"tier"`
	TierNote string  `json:"tier_note"`
	VoltageV float64 `json:"voltage_v"`
	// RatedA is nil when no rated current is known; DatasheetToA when the values do not come from a datasheet.
	RatedA       *float64          `json:"rated_a"`
	DatasheetToA *float64          `json:"datasheet_to_a"`
	TestedToA    float64           `json:"tested_to_a"`
	Sources      []plant.LEDSource `json:"sources"`
	Default      bool              `json:"default"` // the light's own
}

// CatalogChannel is a channel of the driver and the number of LEDs it feeds.
type CatalogChannel struct {
	Name string `json:"name"`
	LEDs int    `json:"leds"`
}

// CatalogPlace is where an aux LED sits: front or button.
type CatalogPlace struct {
	Place string `json:"place"`
}

// CatalogCell is a cell that fits the running light.
type CatalogCell struct {
	ID         string  `json:"id"`
	FormFactor string  `json:"form_factor"`
	CapacityAh float64 `json:"capacity_ah"`
	FullV      float64 `json:"full_v"`
	Default    bool    `json:"default"`
}

// CatalogOther is a light of the bench and its running instances.
type CatalogOther struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Tier is that with the light's own LED.
	Tier string `json:"tier"`
	// Brand is the first part of the name.
	Brand   string           `json:"brand"`
	Target  string           `json:"target"`
	Running []CatalogRunning `json:"running"`
	Command string           `json:"command"` // starts it in an instance of its own
}

// CatalogRunning is an instance; URL is nil when it has no page.
type CatalogRunning struct {
	Instance string  `json:"instance"`
	URL      *string `json:"url"`
}

// RecordingInfo describes a recording of the real light.
type RecordingInfo struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Date   string   `json:"date"`
	Level  *int     `json:"level"`
	StartS *float64 `json:"start_s"`
	EndS   *float64 `json:"end_s"`
	Note   string   `json:"note"`
	Doc    string   `json:"doc"`
}

// Recording is a recording with its rows: t_s, light_pct, lux, head_c, air_c.
type Recording struct {
	RecordingInfo
	DarkLux float64       `json:"dark_lux"`
	RefLux  *float64      `json:"ref_lux"`
	Columns []string      `json:"columns"`
	Samples [][5]*float64 `json:"samples"`
}
