package model

import "testing"

func TestSanitizeModelLimitsDeduplicatesByMatchingName(t *testing.T) {
	got := SanitizeModelLimits(" gpt-4-gizmo-abc, gpt-4-gizmo-def, gpt-4o ")
	want := "gpt-4-gizmo-abc,gpt-4o"
	if got != want {
		t.Fatalf("SanitizeModelLimits() = %q, want %q", got, want)
	}
}

func TestFilterModelsByLimitUsesMatchingName(t *testing.T) {
	limits := ModelLimitsMap("gpt-4-gizmo-abc")
	models := FilterModelsByLimit([]string{"gpt-4-gizmo-def", "gpt-4o"}, limits)
	if len(models) != 1 || models[0] != "gpt-4-gizmo-def" {
		t.Fatalf("FilterModelsByLimit() = %#v, want [gpt-4-gizmo-def]", models)
	}
}

func TestEmptyModelLimitsAreIneffective(t *testing.T) {
	if IsModelLimitsEffective(true, " ") {
		t.Fatal("blank model limits should be ineffective")
	}
}
