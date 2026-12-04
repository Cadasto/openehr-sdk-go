package simplified

// REQ-053 — ctx/history_origin reaches the state HISTORY of an OBSERVATION
// too. No corpus template constrains OBSERVATION.state, so no body key builds
// one; the fill is exercised on a decoded tree directly.

import (
	"encoding/json"
	"testing"
)

// TestREQ053CtxHistoryOriginFillsDataAndState — REQ-053: ctx/history_origin
// gives its time to the data and the state HISTORY of each OBSERVATION that
// has no origin, and leaves an origin the body gives.
func TestREQ053CtxHistoryOriginFillsDataAndState(t *testing.T) {
	origin := map[string]any{"_type": "DV_DATE_TIME", "value": "2021-05-01T12:40:31+02:00"}
	own := map[string]any{"_type": "DV_DATE_TIME", "value": "2021-04-01T00:00:00Z"}
	comp := map[string]any{
		"_type": "COMPOSITION",
		"content": []any{
			map[string]any{
				"_type": "OBSERVATION",
				"data":  map[string]any{"_type": "HISTORY", "events": []any{}},
				"state": map[string]any{"_type": "HISTORY", "events": []any{}},
			},
			map[string]any{
				"_type": "OBSERVATION",
				"data":  map[string]any{"_type": "HISTORY", "origin": own, "events": []any{}},
			},
		},
	}
	budget := &allocBudget{limit: maxTotalNodes}
	if err := applyEntryDefaults(comp, entryDefaults{historyOrigin: origin}, budget); err != nil {
		t.Fatalf("applyEntryDefaults: %v", err)
	}
	content := comp["content"].([]any)
	first, second := content[0].(map[string]any), content[1].(map[string]any)
	for _, check := range []struct {
		name string
		got  any
		want map[string]any
	}{
		{"first data origin", first["data"].(map[string]any)["origin"], origin},
		{"first state origin", first["state"].(map[string]any)["origin"], origin},
		{"second data origin", second["data"].(map[string]any)["origin"], own},
	} {
		got, _ := json.Marshal(check.got)
		want, _ := json.Marshal(check.want)
		if string(got) != string(want) {
			t.Errorf("%s = %s, want %s", check.name, got, want)
		}
	}
	if budget.n != 2 {
		t.Errorf("budget charged %d, want 2, one per origin placed", budget.n)
	}
}
