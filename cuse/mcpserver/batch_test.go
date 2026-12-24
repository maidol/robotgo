package mcpserver

import (
	"context"
	"image"
	"image/color"
	"strconv"
	"strings"
	"testing"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newPatternedImg(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(w-1, h-1, color.RGBA{G: 255, A: 255})
	return img
}

func TestBatchSuccessSequence(t *testing.T) {
	// 判据 1: [left_click, type, key enter]：driver 依次收到 Move/Click、Type 或 Paste、KeyTap；返回三项都是 OK。
	driver := &testDriver{}
	gate := &testGate{}
	exec := newTestExecutor(t, driver, gate)
	m := newTestMCP(t, exec)
	defer m.cleanup()

	args := map[string]any{
		"actions": []map[string]any{
			{"action": "left_click", "coordinate": []int{500, 180}},
			{"action": "type", "text": "short"},
			{"action": "key", "text": "enter"},
		},
	}
	result := callTool(t, m, "batch", args)
	if result.IsError {
		for _, c := range result.Content {
			t.Logf("content: %s", c.(*mcp.TextContent).Text)
		}
		t.Fatalf("expected batch success, got error: %+v", result)
	}
	if len(result.Content) != 3 {
		t.Fatalf("expected 3 results, got %d", len(result.Content))
	}
	for i, c := range result.Content {
		txt := c.(*mcp.TextContent).Text
		if !strings.HasSuffix(txt, ": OK") {
			t.Fatalf("expected item %d to end with : OK, got %q", i+1, txt)
		}
	}
	if driver.inputCalls < 3 {
		t.Fatalf("expected at least 3 input calls, got %d", driver.inputCalls)
	}
}

func TestBatchSecondActionFailureStopsFurtherActions(t *testing.T) {
	// 判据 2: 第二项失败（比如保护窗口拒绝 type）：第三项返回 Not executed…，driver 没收到第三项的调用；整体标为错误，结果仍然有三项。
	gate := &testGate{}
	fd := newFakeTestDriver()
	fd.foregroundTitle = "main.go - Visual Studio Code"

	exec, err := cuse.NewExecutor(fd, gate, cuse.ScaleConfig{MaxLongEdge: 1920, MaxPixels: 1920 * 1080})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	m := newTestMCP(t, exec)
	defer m.cleanup()

	args := map[string]any{
		"actions": []map[string]any{
			{"action": "mouse_move", "coordinate": []int{100, 200}},
			{"action": "type", "text": "hello"},
			{"action": "key", "text": "enter"},
		},
	}
	result := callTool(t, m, "batch", args)
	if !result.IsError {
		t.Fatalf("expected batch IsError=true")
	}
	if len(result.Content) != 3 {
		t.Fatalf("expected 3 items, got %d", len(result.Content))
	}

	item1 := result.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(item1, "action 1 (mouse_move): OK") {
		t.Fatalf("item 1: %q", item1)
	}
	item2 := result.Content[1].(*mcp.TextContent).Text
	if !strings.Contains(item2, "the focused window is protected") {
		t.Fatalf("item 2: %q", item2)
	}
	item3 := result.Content[2].(*mcp.TextContent).Text
	if !strings.Contains(item3, "Not executed: an earlier computer action in this turn failed") {
		t.Fatalf("item 3: %q", item3)
	}
	if fd.keyTaps != 0 {
		t.Fatalf("KeyTap was called despite earlier failure: %d", fd.keyTaps)
	}
}

func TestBatchUnknownActionFailsPrevalidationZeroDriverCalls(t *testing.T) {
	// 判据 3: 第三项的 action 名不认识：整批拒绝，driver 一次都没被调用（第一项的点击也没发生）。
	driver := &testDriver{}
	gate := &testGate{}
	exec := newTestExecutor(t, driver, gate)
	m := newTestMCP(t, exec)
	defer m.cleanup()

	args := map[string]any{
		"actions": []map[string]any{
			{"action": "left_click", "coordinate": []int{500, 180}},
			{"action": "type", "text": "hello"},
			{"action": "unknown_action_xyz", "coordinate": []int{10, 10}},
		},
	}
	result := callTool(t, m, "batch", args)
	if !result.IsError {
		t.Fatalf("expected error for unknown action")
	}
	if driver.inputCalls != 0 {
		t.Fatalf("driver was called %d times during prevalidation failure", driver.inputCalls)
	}
}

func TestBatchLimits(t *testing.T) {
	// 判据 4: 21 项 → 拒绝；wait 合计 31 秒 → 拒绝；截图放在中间 → 拒绝。三种情况下 driver 都没被调用。
	driver := &testDriver{}
	gate := &testGate{}
	exec := newTestExecutor(t, driver, gate)
	m := newTestMCP(t, exec)
	defer m.cleanup()

	// 1. 21 items -> reject
	actions21 := make([]map[string]any, 21)
	for i := range actions21 {
		actions21[i] = map[string]any{"action": "cursor_position"}
	}
	res21 := callTool(t, m, "batch", map[string]any{"actions": actions21})
	if !res21.IsError {
		t.Fatalf("expected 21 items to be rejected")
	}
	if driver.inputCalls != 0 {
		t.Fatalf("driver was called on 21 items failure")
	}

	// Exactly 20 items -> allowed
	actions20 := make([]map[string]any, 20)
	for i := range actions20 {
		actions20[i] = map[string]any{"action": "cursor_position"}
	}
	res20 := callTool(t, m, "batch", map[string]any{"actions": actions20})
	if res20.IsError {
		t.Fatalf("expected 20 items to be allowed, got: %+v", res20)
	}

	// 2. wait sum 31s -> reject
	actionsWait31 := []map[string]any{
		{"action": "wait", "duration": 15},
		{"action": "wait", "duration": 16},
	}
	resW31 := callTool(t, m, "batch", map[string]any{"actions": actionsWait31})
	if !resW31.IsError {
		t.Fatalf("expected 31s wait to be rejected")
	}

	// Exactly 30s wait -> allowed (use small timeout ctx in test to avoid sleeping 30s)
	actionsWait30 := []map[string]any{
		{"action": "wait", "duration": 0},
		{"action": "wait", "duration": 30},
	}
	cancCtx, cancel := context.WithCancel(context.Background())
	cancel()
	resW30, _ := m.client.CallTool(cancCtx, &mcp.CallToolParams{Name: "batch", Arguments: map[string]any{"actions": actionsWait30}})
	if resW30 != nil && len(resW30.Content) > 0 {
		txt := resW30.Content[0].(*mcp.TextContent).Text
		if strings.Contains(txt, "maximum total wait time") {
			t.Fatalf("30s wait should not exceed maximum total wait time: %s", txt)
		}
	}

	// 3. screenshot in middle -> reject
	actionsMidScreen := []map[string]any{
		{"action": "screenshot"},
		{"action": "cursor_position"},
	}
	resMid := callTool(t, m, "batch", map[string]any{"actions": actionsMidScreen})
	if !resMid.IsError {
		t.Fatalf("expected mid-screenshot to be rejected")
	}
	if !strings.Contains(resMid.Content[0].(*mcp.TextContent).Text, "can only be the last action") {
		t.Fatalf("expected last action error message, got: %s", resMid.Content[0].(*mcp.TextContent).Text)
	}

	// 4. nested batch -> reject
	actionsNestedBatch := []map[string]any{
		{"action": "batch", "actions": []any{}},
	}
	resNest := callTool(t, m, "batch", map[string]any{"actions": actionsNestedBatch})
	if !resNest.IsError {
		t.Fatalf("expected nested batch to be rejected")
	}

	// 5. repeat > 100 -> reject
	actionsRepeat := []map[string]any{
		{"action": "key", "text": "a", "repeat": 101},
	}
	resRep := callTool(t, m, "batch", map[string]any{"actions": actionsRepeat})
	if !resRep.IsError {
		t.Fatalf("expected repeat > 100 to be rejected")
	}
	if !strings.Contains(resRep.Content[0].(*mcp.TextContent).Text, "repeat must not exceed 100") {
		t.Fatalf("expected repeat error message, got: %s", resRep.Content[0].(*mcp.TextContent).Text)
	}
}

func TestBatchLastActionScreenshotReturnsImage(t *testing.T) {
	// 判据 5: 最后一项是截图：返回里有一张 PNG。
	driver := &testDriver{}
	driver.captureImg = newPatternedImg(1920, 1080)
	gate := &testGate{}
	exec := newTestExecutor(t, driver, gate)
	m := newTestMCP(t, exec)
	defer m.cleanup()

	args := map[string]any{
		"actions": []map[string]any{
			{"action": "cursor_position"},
			{"action": "screenshot"},
		},
	}
	result := callTool(t, m, "batch", args)
	if result.IsError {
		t.Fatalf("expected batch success, got error: %+v", result)
	}

	foundImg := false
	for _, c := range result.Content {
		if img, ok := c.(*mcp.ImageContent); ok {
			foundImg = true
			if img.MIMEType != "image/png" || len(img.Data) == 0 {
				t.Fatalf("invalid image content: %+v", img)
			}
		}
	}
	if !foundImg {
		t.Fatalf("no ImageContent found in result: %+v", result.Content)
	}
}

func TestBatchSchemaHasNoUnions(t *testing.T) {
	// 判据 6: tools/list 里批量工具的 schema 不含 oneOf、anyOf，也没有数组形式的 type（测试遍历整个 schema 断言）。
	driver := &testDriver{}
	gate := &testGate{}
	exec := newTestExecutor(t, driver, gate)
	m := newTestMCP(t, exec)
	defer m.cleanup()

	toolsList, err := m.client.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}

	var batchTool *mcp.Tool
	for _, tool := range toolsList.Tools {
		if tool.Name == "batch" {
			batchTool = tool
			break
		}
	}
	if batchTool == nil {
		t.Fatalf("batch tool not found in list")
	}

	var checkNoUnions func(val any, path string)
	checkNoUnions = func(val any, path string) {
		switch node := val.(type) {
		case map[string]any:
			for k, v := range node {
				if k == "oneOf" || k == "anyOf" || k == "allOf" {
					t.Fatalf("found forbidden union %q at %s", k, path)
				}
				if k == "type" {
					if _, isSlice := v.([]any); isSlice {
						t.Fatalf("found forbidden slice type at %s: %v", path, v)
					}
					if _, isSliceStr := v.([]string); isSliceStr {
						t.Fatalf("found forbidden slice type at %s: %v", path, v)
					}
				}
				checkNoUnions(v, path+"."+k)
			}
		case []any:
			for i, v := range node {
				checkNoUnions(v, path+"[i]")
				_ = i
			}
		}
	}

	checkNoUnions(batchTool.InputSchema, "root")
	schema := batchTool.InputSchema.(map[string]any)
	properties := schema["properties"].(map[string]any)
	param, _ := properties["actions_json"].(map[string]any)
	required, _ := schema["required"].([]any)
	if len(properties) != 1 || param["type"] != "string" || len(required) != 1 || required[0] != "actions_json" {
		t.Fatalf("want only a required actions_json string in tools/list, got %#v", schema)
	}
}

func TestBatchActionsJSON(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	result := callTool(t, m, "batch", map[string]any{
		"actions_json": `[{"action":"cursor_position"},{"action":"wait","duration":0}]`,
	})
	if result.IsError || len(result.Content) != 2 {
		t.Fatalf("want two successful actions, got error=%v content=%v", result.IsError, result.Content)
	}
	for i, want := range []string{"action 1 (cursor_position):", "action 2 (wait):"} {
		if text := result.Content[i].(*mcp.TextContent).Text; !strings.HasPrefix(text, want) {
			t.Fatalf("result %d: want prefix %q, got %q", i, want, text)
		}
	}
}

func TestBatchActionsJSONRejectsInvalidInputBeforeExecution(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	const first = `[{"action":"left_click","coordinate":[500,180]},`
	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"invalid JSON", map[string]any{"actions_json": first}, "actions_json must encode a non-empty array"},
		{"wrong parameter type", map[string]any{"actions_json": []any{}}, "actions_json must be a string"},
		{"both formats", map[string]any{"actions_json": `[{"action":"cursor_position"}]`, "actions": []map[string]any{{"action": "left_click"}}}, "provide exactly one"},
		{"unexpected parameter", map[string]any{"actions_json": first + `{"action":"cursor_position","duration":0}]`}, `batch item 2: mcpserver: unexpected argument "duration"`},
		{"missing required parameter", map[string]any{"actions_json": first + `{"action":"key"}]`}, `batch item 2: mcpserver: missing required argument "text"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := callTool(t, m, "batch", tc.args)
			if !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, tc.want) || driver.inputCalls != 0 {
				t.Fatalf("want %q and no input; got error=%v content=%v inputs=%d", tc.want, result.IsError, result.Content, driver.inputCalls)
			}
		})
	}
}

// Models copy the example in the actions_json description, so it must run as written.
func TestBatchActionsJSONDescriptionExampleRuns(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	desc := batchSchema()["properties"].(map[string]any)["actions_json"].(map[string]any)["description"].(string)
	example, ok := extractBetween(desc, "Example: ", " Screenshot or zoom must be last.")
	if !ok {
		t.Fatalf("description has no example: %q", desc)
	}
	result := callTool(t, m, "batch", map[string]any{"actions_json": strings.TrimSuffix(example, ".")})
	if result.IsError || len(result.Content) != 7 {
		t.Fatalf("example failed: error=%v content=%v", result.IsError, result.Content)
	}
	if _, ok := result.Content[6].(*mcp.ImageContent); !ok || driver.keyTaps != 2 {
		t.Fatalf("want a final screenshot and 2 key presses, got %T and %d", result.Content[6], driver.keyTaps)
	}
}

func TestBatchActionsJSONDescriptionScrollAndDragRun(t *testing.T) {
	desc := batchSchema()["properties"].(map[string]any)["actions_json"].(map[string]any)["description"].(string)
	for _, tc := range []struct{ name, start, end string }{
		{"scroll", "Scroll is ", ". Drag is "},
		{"drag", "Drag is ", ", where coordinate is the end point."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			example, ok := extractBetween(desc, tc.start, tc.end)
			if !ok {
				t.Fatalf("description has no %s example: %q", tc.name, desc)
			}
			driver := &testDriver{}
			m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
			defer m.cleanup()
			result := callTool(t, m, "batch", map[string]any{"actions_json": "[" + example + "]"})
			if result.IsError || driver.inputCalls == 0 {
				t.Fatalf("example %s: error=%v inputs=%d content=%v", example, result.IsError, driver.inputCalls, result.Content)
			}
		})
	}
}

type fakeTestDriver struct {
	*testDriver
	foregroundTitle string
}

func newFakeTestDriver() *fakeTestDriver {
	return &fakeTestDriver{
		testDriver: &testDriver{},
	}
}

func (d *fakeTestDriver) ForegroundTitle() string {
	return d.foregroundTitle
}

func TestBatchWaitExactly30SecondsPassesTheCap(t *testing.T) {
	// 判据 4 的边界：wait 合计正好 30 秒不超限。第 2 项缺 text，校验应停在第 2 项而不是报 wait 超限，整批不执行。
	driver := &testDriver{}
	gate := &testGate{}
	m := newTestMCP(t, newTestExecutor(t, driver, gate))
	defer m.cleanup()

	result := callTool(t, m, "batch", map[string]any{"actions": []map[string]any{
		{"action": "wait", "duration": 30},
		{"action": "key"},
	}})
	text := result.Content[0].(*mcp.TextContent).Text
	if !result.IsError || !strings.HasPrefix(text, "batch item 2: ") || driver.inputCalls != 0 {
		t.Fatalf("want rejection at item 2 (30s wait is within the cap), got IsError=%v text=%q inputs=%d", result.IsError, text, driver.inputCalls)
	}
}

type batchTestExecutor func(context.Context, []cuse.Action) []cuse.Result

func (f batchTestExecutor) Execute(ctx context.Context, actions []cuse.Action) []cuse.Result {
	return f(ctx, actions)
}

func TestBatchWaitBudgetIncludesHoldKey(t *testing.T) {
	for _, tc := range []struct {
		name, actions string
		wantError     bool
	}{
		{"over budget", `[{"action":"wait","duration":20},{"action":"hold_key","text":"a","duration":11}]`, true},
		{"exactly 30 seconds", `[{"action":"wait","duration":20},{"action":"hold_key","text":"a","duration":10}]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			executor := batchTestExecutor(func(_ context.Context, actions []cuse.Action) []cuse.Result {
				calls++
				return make([]cuse.Result, len(actions))
			})
			ctx := context.Background()
			result, err := handleBatch(ctx, ctx, executor, []byte(`{"actions_json":`+strconv.Quote(tc.actions)+`}`))
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantError {
				if !result.IsError || calls != 0 || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "maximum total wait time") {
					t.Fatalf("want budget rejection before execution, got IsError=%v calls=%d content=%v", result.IsError, calls, result.Content)
				}
			} else if result.IsError || calls != 1 || len(result.Content) != 2 {
				t.Fatalf("want both actions accepted, got IsError=%v calls=%d content=%v", result.IsError, calls, result.Content)
			}
		})
	}
}

func TestBatchAcceptsEmptyCrossToolPlaceholder(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	result := callTool(t, m, "batch", map[string]any{"actions": []map[string]any{
		{"action": "cursor_position", "duration": 0},
	}})
	if result.IsError {
		t.Fatalf("expected empty placeholder from flat schema to be ignored, got: %s", result.Content[0].(*mcp.TextContent).Text)
	}
}

func TestBatchRejectsNonEmptyCrossToolPlaceholderBeforeExecution(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	result := callTool(t, m, "batch", map[string]any{"actions": []map[string]any{
		{"action": "left_click", "coordinate": []int{500, 180}},
		{"action": "cursor_position", "duration": 1},
	}})
	if !result.IsError {
		t.Fatal("expected non-empty cross-tool argument to be rejected")
	}
	if text := result.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, `unexpected argument "duration"`) {
		t.Fatalf("expected duration argument error, got: %s", text)
	}
	if driver.inputCalls != 0 {
		t.Fatalf("driver was called %d times before batch validation completed", driver.inputCalls)
	}
}

func TestBatchRejectsUnknownEmptyArgumentBeforeExecution(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	result := callTool(t, m, "batch", map[string]any{"actions": []map[string]any{
		{"action": "left_click", "coordinate": []int{500, 180}},
		{"action": "cursor_position", "unknown": ""},
	}})
	if !result.IsError {
		t.Fatal("expected unknown argument to be rejected")
	}
	if text := result.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, `unexpected argument "unknown"`) {
		t.Fatalf("expected unknown argument error, got: %s", text)
	}
	if driver.inputCalls != 0 {
		t.Fatalf("driver was called %d times before batch validation completed", driver.inputCalls)
	}
}
