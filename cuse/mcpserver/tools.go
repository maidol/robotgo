// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// http://www.apache.org/licenses/LICENSE-2.0>
//
// This file may not be copied, modified, or distributed
// except according to those terms.

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type toolSpec struct {
	name        string
	description string
	action      string
	schema      map[string]any
	batchOnly   bool
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	if properties == nil {
		properties = map[string]any{}
	}
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) != 0 {
		schema["required"] = required
	}
	return schema
}

func stringSchema() map[string]any  { return map[string]any{"type": "string"} }
func integerSchema() map[string]any { return map[string]any{"type": "integer"} }

func pointSchema() map[string]any {
	return map[string]any{"type": "array", "items": integerSchema(), "minItems": 2, "maxItems": 2}
}

func regionSchema() map[string]any {
	return map[string]any{"type": "array", "items": integerSchema(), "minItems": 4, "maxItems": 4}
}

const (
	keyChordRule = "with + (e.g. ctrl+s); modifiers are ctrl, shift, alt, win."
	keyNamesRule = "Key names are case-insensitive: a-z, 0-9, f1-f24, enter, tab, esc, backspace, delete, space, up, down, left, right, home, end, pageup, pagedown."
)

var toolSpecs = []toolSpec{
	{name: "screenshot", description: "Capture the full display and return it as an image.", action: "screenshot", schema: objectSchema(nil)},
	{name: "zoom", description: "Capture a region at full resolution.", action: "zoom", schema: objectSchema(map[string]any{"region": regionSchema()}, "region")},
	{name: "left_click", description: "Click the left mouse button.", action: "left_click", schema: clickSchema()},
	{name: "right_click", description: "Click the right mouse button.", action: "right_click", schema: clickSchema()},
	{name: "middle_click", description: "Click the middle mouse button.", action: "middle_click", schema: clickSchema()},
	{name: "double_click", description: "Double-click the left mouse button.", action: "double_click", schema: clickSchema()},
	{name: "triple_click", description: "Triple-click the left mouse button.", action: "triple_click", schema: clickSchema()},
	{name: "left_click_drag", description: "Drag the left mouse button.", action: "left_click_drag", schema: objectSchema(map[string]any{"start_coordinate": pointSchema(), "coordinate": pointSchema(), "text": stringSchema()}, "start_coordinate", "coordinate")},
	{name: "mouse_move", description: "Move the mouse cursor without clicking. Clicks and scroll take a coordinate themselves; do not call this before them.", action: "mouse_move", schema: objectSchema(map[string]any{"coordinate": pointSchema()}, "coordinate")},
	{name: "left_mouse_down", description: "Press the left mouse button at the current position.", action: "left_mouse_down", schema: objectSchema(nil)},
	{name: "left_mouse_up", description: "Release the left mouse button at the current position.", action: "left_mouse_up", schema: objectSchema(nil)},
	{name: "cursor_position", description: "Report the cursor position.", action: "cursor_position", schema: objectSchema(nil)},
	{name: "scroll", description: "Scroll the mouse wheel.", action: "scroll", schema: objectSchema(map[string]any{
		"scroll_direction": map[string]any{"type": "string", "enum": []string{"up", "down", "left", "right"}},
		"scroll_amount":    integerSchema(), "coordinate": pointSchema(), "text": stringSchema(),
	}, "scroll_direction", "scroll_amount")},
	{name: "type", description: "Type literal text.", action: "type", schema: objectSchema(map[string]any{"text": stringSchema()}, "text")},
	{name: "key", description: "Press a key or key combination. Join chords " + keyChordRule + " " + keyNamesRule, action: "key", schema: objectSchema(map[string]any{"text": stringSchema(), "repeat": integerSchema()}, "text")},
	{name: "hold_key", description: "Hold a key for a duration in seconds.", action: "hold_key", schema: objectSchema(map[string]any{"text": stringSchema(), "duration": map[string]any{"type": "number"}}, "text", "duration")},
	{name: "wait", description: "Wait for a duration in seconds. Do not call it alone: put it in a batch after the action it waits for, and end that batch with screenshot.", action: "wait", schema: objectSchema(map[string]any{"duration": map[string]any{"type": "number"}}, "duration")},
	{name: "goto_cell", description: "Select a spreadsheet cell by its A1 address using the keyboard (batch only).", action: "goto_cell", schema: objectSchema(map[string]any{"cell": stringSchema()}, "cell"), batchOnly: true},
	{name: "paste_block", description: "Paste text through the clipboard regardless of length (batch only). OK means the text was verified on the clipboard and the paste keys were sent; the tool cannot see the application's cells, so OK does not mean the paste took effect. Click the target spreadsheet cell first so the keyboard focus is on the grid, and check the screenshot after pasting.", action: "paste_block", schema: objectSchema(map[string]any{"text": stringSchema()}, "text"), batchOnly: true},
}

const spreadsheetBatchRule = ` Spreadsheets: goto_cell selects a cell by its A1 address using keyboard only; paste_block pastes its text through the clipboard regardless of length. paste_block OK means the text was verified on the clipboard and the paste keys were sent; the tool cannot see the application's cells, so check the screenshot after pasting. Click the target spreadsheet cell first so the keyboard focus is on the grid. To enter a table, goto_cell the top-left cell, then paste_block all rows as one block with Tab between columns and newline between rows; to fix one cell, goto_cell it, then paste_block the value or formula. Do not rely on where the cursor was left by an earlier batch. goto_cell sends keys to the foreground window, so make sure the spreadsheet is in front. goto_cell is not guaranteed correct when the sheet has frozen panes or hidden rows/columns. With Scroll Lock on, arrow keys scroll the sheet instead of moving the selection. Addresses are limited to columns A-AZ and rows 1-200. paste_block fails without typing if the clipboard holds non-text data or another program changes it after it is written. Example: {"actions_json":"[{\"action\":\"goto_cell\",\"cell\":\"A1\"},{\"action\":\"paste_block\",\"text\":\"a\\tb\\n1\\t2\"},{\"action\":\"screenshot\"}]"}`

func clickSchema() map[string]any {
	return objectSchema(map[string]any{"coordinate": pointSchema(), "text": stringSchema()})
}

func translateAction(name string, raw json.RawMessage) (cuse.Action, error) {
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil || args == nil {
		return cuse.Action{}, fmt.Errorf("mcpserver: %s arguments must be an object", name)
	}
	spec, ok := toolSpecByName(name)
	if !ok {
		return cuse.Action{}, fmt.Errorf("mcpserver: unknown tool %q", name)
	}
	if err := validateArguments(spec.schema, args); err != nil {
		return cuse.Action{}, err
	}

	action := cuse.Action{Name: spec.action}
	if data, ok := args["coordinate"]; ok {
		point, err := decodePoint(data, "coordinate")
		if err != nil {
			return cuse.Action{}, err
		}
		action.Coordinate = point
	}
	if data, ok := args["region"]; ok {
		var values []int
		if err := json.Unmarshal(data, &values); err != nil || len(values) != 4 {
			return cuse.Action{}, errors.New("mcpserver: region must contain four integers")
		}
		action.Region = &cuse.Region{X0: values[0], Y0: values[1], X1: values[2], Y1: values[3]}
	}
	if data, ok := args["start_coordinate"]; ok {
		point, err := decodePoint(data, "start_coordinate")
		if err != nil {
			return cuse.Action{}, err
		}
		action.Start = point
	}
	if data, ok := args["coordinate"]; ok && name == "left_click_drag" {
		point, err := decodePoint(data, "coordinate")
		if err != nil {
			return cuse.Action{}, err
		}
		action.End = point
	}
	if data, ok := args["text"]; ok {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return cuse.Action{}, errors.New("mcpserver: text must be a string")
		}
		switch name {
		case "type":
			action.Text = text
		case "paste_block":
			action.Text = text
		case "key", "hold_key":
			action.Key = text
		default:
			if text != "" {
				action.Modifiers = strings.Split(text, "+")
			}
		}
	}
	if data, ok := args["cell"]; ok {
		var cell string
		if err := json.Unmarshal(data, &cell); err != nil {
			return cuse.Action{}, errors.New("mcpserver: cell must be a string")
		}
		action.Cell = cell
	}
	if data, ok := args["repeat"]; ok {
		if err := json.Unmarshal(data, &action.Repeat); err != nil {
			return cuse.Action{}, errors.New("mcpserver: repeat must be an integer")
		}
	} else if name == "key" {
		action.Repeat = 1
	}
	if data, ok := args["scroll_amount"]; ok {
		if err := json.Unmarshal(data, &action.Amount); err != nil {
			return cuse.Action{}, errors.New("mcpserver: scroll_amount must be an integer")
		}
	}
	if data, ok := args["scroll_direction"]; ok {
		if err := json.Unmarshal(data, &action.Direction); err != nil {
			return cuse.Action{}, errors.New("mcpserver: scroll_direction must be a string")
		}
	}
	if data, ok := args["duration"]; ok {
		var seconds float64
		if err := json.Unmarshal(data, &seconds); err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
			return cuse.Action{}, errors.New("mcpserver: duration must be a finite non-negative number of seconds")
		}
		nanoseconds := seconds * float64(time.Second)
		if nanoseconds >= float64(math.MaxInt64) {
			return cuse.Action{}, errors.New("mcpserver: duration exceeds the supported range")
		}
		action.Duration = time.Duration(nanoseconds)
	}
	if name == "goto_cell" {
		parsed, err := cuse.ParseCell(action.Cell)
		if err != nil {
			return cuse.Action{}, err
		}
		action.Cell = parsed.Name
	}
	if name == "paste_block" {
		if err := cuse.ValidatePasteBlockText(action.Text); err != nil {
			return cuse.Action{}, err
		}
	}
	return action, nil
}

func validateArguments(schema map[string]any, args map[string]json.RawMessage) error {
	properties := schema["properties"].(map[string]any)
	for key, raw := range args {
		property, ok := properties[key]
		if !ok {
			return fmt.Errorf("mcpserver: unexpected argument %q", key)
		}
		if err := validateJSONValue(raw, property.(map[string]any)); err != nil {
			return fmt.Errorf("mcpserver: invalid argument %q: %w", key, err)
		}
	}
	if requiredFields, ok := schema["required"].([]string); ok {
		for _, required := range requiredFields {
			if _, ok := args[required]; !ok {
				return fmt.Errorf("mcpserver: missing required argument %q", required)
			}
		}
	}
	return nil
}

func validateJSONValue(raw json.RawMessage, schema map[string]any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	switch schema["type"] {
	case "string":
		if _, ok := value.(string); !ok {
			return errors.New("must be a string")
		}
	case "integer":
		number, ok := value.(json.Number)
		if !ok {
			return errors.New("must be an integer")
		}
		if _, err := number.Int64(); err != nil {
			return errors.New("must be an integer")
		}
	case "number":
		number, ok := value.(json.Number)
		if !ok {
			return errors.New("must be a number")
		}
		if _, err := number.Float64(); err != nil {
			return errors.New("must be a finite number")
		}
	case "array":
		values, ok := value.([]any)
		if !ok {
			return errors.New("must be an array")
		}
		if minimum, ok := schema["minItems"].(int); ok && len(values) < minimum {
			return fmt.Errorf("must contain at least %d items", minimum)
		}
		if maximum, ok := schema["maxItems"].(int); ok && len(values) > maximum {
			return fmt.Errorf("must contain at most %d items", maximum)
		}
		itemSchema, ok := schema["items"].(map[string]any)
		if !ok {
			return errors.New("must have item schema")
		}
		for _, item := range values {
			encoded, err := json.Marshal(item)
			if err != nil {
				return err
			}
			if err := validateJSONValue(encoded, itemSchema); err != nil {
				return err
			}
		}
	case "object":
		if _, ok := value.(map[string]any); !ok {
			return errors.New("must be an object")
		}
	}
	if enumValues, ok := schema["enum"].([]string); ok {
		text, ok := value.(string)
		if !ok {
			return errors.New("must be a string enum")
		}
		matched := false
		for _, candidate := range enumValues {
			if text == candidate {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("must be one of %v", enumValues)
		}
	}
	return nil
}

func decodePoint(data json.RawMessage, name string) (*cuse.Point, error) {
	var values []int
	if err := json.Unmarshal(data, &values); err != nil || len(values) != 2 {
		return nil, fmt.Errorf("mcpserver: %s must contain two integers", name)
	}
	return &cuse.Point{X: values[0], Y: values[1]}, nil
}

// maxBatchActions caps one batch call.
const maxBatchActions = 20

// maxBatchWait caps the combined wait and hold_key duration of one batch call.
const maxBatchWait = 30 * time.Second

func batchSchema() map[string]any {
	// Some clients make every advertised item property required, even when
	// the schema marks it optional. Keep action-specific fields inside JSON.
	return objectSchema(map[string]any{
		"actions_json": map[string]any{
			"type":        "string",
			"description": `A JSON array of 1–20 action objects; the string starts with [ and ends with ]. For each item use "action" for the tool name (or goto_cell / paste_block) and include only its arguments. Clicks take "coordinate":[x,y], not x and y. key takes "text", not key; Enter is {"action":"key","text":"enter"}. wait takes seconds, not milliseconds. Scroll is {"action":"scroll","coordinate":[500,300],"scroll_direction":"down","scroll_amount":5}. Drag is {"action":"left_click_drag","start_coordinate":[100,200],"coordinate":[300,200]}, where coordinate is the end point. Example: [{"action":"left_click","coordinate":[500,300]},{"action":"key","text":"ctrl+a"},{"action":"type","text":"abc"},{"action":"key","text":"enter"},{"action":"wait","duration":1.5},{"action":"screenshot"}]. Screenshot or zoom must be last.`,
		},
	}, "actions_json")
}

// translateBatchItem validates one batch item with the same rules as the
// single tool, after allowing empty placeholders only for the legacy format.
func translateBatchItem(raw json.RawMessage, legacy bool) (string, cuse.Action, error) {
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil || args == nil {
		return "", cuse.Action{}, errors.New("mcpserver: each batch item must be an object")
	}
	var name string
	if err := json.Unmarshal(args["action"], &name); err != nil || name == "" {
		return "", cuse.Action{}, errors.New(`mcpserver: each batch item needs a string "action"`)
	}
	delete(args, "action")
	if spec, ok := toolSpecByName(name); legacy && ok {
		properties := spec.schema["properties"].(map[string]any)
		for key, value := range args {
			if _, ok := properties[key]; ok || !isEmptyBatchPlaceholder(value) {
				continue
			}
			for _, other := range toolSpecs {
				if _, ok := other.schema["properties"].(map[string]any)[key]; ok {
					delete(args, key)
					break
				}
			}
		}
	}
	rest, err := json.Marshal(args)
	if err != nil {
		return name, cuse.Action{}, err
	}
	action, err := translateAction(name, rest)
	if err != nil {
		return name, cuse.Action{}, err
	}
	if name == "key" && action.Repeat > 100 {
		return name, cuse.Action{}, errors.New("mcpserver: repeat must not exceed 100")
	}
	return name, action, nil
}

func isEmptyBatchPlaceholder(raw json.RawMessage) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return false
	}
	switch value := value.(type) {
	case nil:
		return true
	case string:
		return value == ""
	case json.Number:
		number, err := value.Float64()
		return err == nil && number == 0
	case []any:
		return len(value) == 0
	case map[string]any:
		return len(value) == 0
	default:
		return false
	}
}

func toolSpecByName(name string) (toolSpec, bool) {
	for _, spec := range toolSpecs {
		if spec.name == name {
			return spec, true
		}
	}
	return toolSpec{}, false
}

func handleTool(callCtx, rootCtx context.Context, executor Executor, spec toolSpec, raw json.RawMessage) (*mcp.CallToolResult, error) {
	action, err := translateAction(spec.name, raw)
	if err != nil {
		return toolError(err), nil
	}
	if spec.name == "key" && action.Repeat > 100 {
		return toolError(errors.New("mcpserver: repeat must not exceed 100")), nil
	}
	ctx, cancel := context.WithCancel(callCtx)
	stop := context.AfterFunc(rootCtx, cancel)
	defer func() {
		stop()
		cancel()
	}()
	results := executor.Execute(ctx, []cuse.Action{action})
	if len(results) != 1 {
		return toolError(errors.New("mcpserver: executor returned an unexpected result count")), nil
	}
	result := results[0]
	if result.Err != nil {
		return toolError(result.Err), nil
	}
	if len(result.PNG) != 0 {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: result.PNG, MIMEType: "image/png"}}}, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: result.Text}}}, nil
}

func handleBatch(callCtx, rootCtx context.Context, executor Executor, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(raw, &input); err != nil || input == nil {
		return toolError(errors.New("mcpserver: batch arguments must be an object")), nil
	}
	legacyArray, legacy := input["actions"]
	encoded, current := input["actions_json"]
	if legacy == current {
		return toolError(errors.New("mcpserver: provide exactly one of actions_json or actions")), nil
	}
	for key := range input {
		if key != "actions" && key != "actions_json" {
			return toolError(fmt.Errorf("mcpserver: unexpected argument %q", key)), nil
		}
	}
	var items []json.RawMessage
	if legacy {
		if err := json.Unmarshal(legacyArray, &items); err != nil || len(items) == 0 {
			return toolError(errors.New("mcpserver: actions must be a non-empty array")), nil
		}
	} else {
		var text *string
		if err := json.Unmarshal(encoded, &text); err != nil || text == nil {
			return toolError(errors.New("mcpserver: actions_json must be a string")), nil
		}
		if err := json.Unmarshal([]byte(*text), &items); err != nil || len(items) == 0 {
			return toolError(errors.New("mcpserver: actions_json must encode a non-empty array")), nil
		}
	}
	if len(items) > maxBatchActions {
		return toolError(fmt.Errorf("mcpserver: batch exceeds %d actions", maxBatchActions)), nil
	}

	actions := make([]cuse.Action, len(items))
	names := make([]string, len(items))
	var totalWait time.Duration
	for i, rawItem := range items {
		name, action, err := translateBatchItem(rawItem, legacy)
		if err != nil {
			return toolError(fmt.Errorf("batch item %d: %w", i+1, err)), nil
		}
		if (name == "screenshot" || name == "zoom") && i != len(items)-1 {
			return toolError(fmt.Errorf("batch item %d: %s can only be the last action in a batch", i+1, name)), nil
		}
		if name == "wait" || name == "hold_key" {
			if action.Duration > maxBatchWait-totalWait {
				return toolError(fmt.Errorf("batch exceeds maximum total wait time of %s", maxBatchWait)), nil
			}
			totalWait += action.Duration
		}
		names[i] = name
		actions[i] = action
	}

	ctx, cancel := context.WithCancel(callCtx)
	stop := context.AfterFunc(rootCtx, cancel)
	defer func() {
		stop()
		cancel()
	}()

	results := executor.Execute(ctx, actions)
	if len(results) != len(actions) {
		return toolError(errors.New("mcpserver: executor returned an unexpected result count")), nil
	}

	var contents []mcp.Content
	hasError := false
	for i, res := range results {
		statusText := res.Text
		if res.Err != nil {
			hasError = true
			statusText = res.Err.Error()
		}
		contents = append(contents, &mcp.TextContent{
			Text: fmt.Sprintf("action %d (%s): %s", i+1, names[i], statusText),
		})
	}

	lastIdx := len(results) - 1
	if lastIdx >= 0 && (names[lastIdx] == "screenshot" || names[lastIdx] == "zoom") && results[lastIdx].Err == nil && len(results[lastIdx].PNG) > 0 {
		contents = append(contents, &mcp.ImageContent{
			Data:     results[lastIdx].PNG,
			MIMEType: "image/png",
		})
	}

	return &mcp.CallToolResult{
		IsError: hasError,
		Content: contents,
	}, nil
}

func toolError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}
