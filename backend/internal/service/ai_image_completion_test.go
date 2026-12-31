package service

import (
	"strings"
	"testing"
)

func TestCompletionMarketingThemesStartWithHeroThenSceneForEveryBatch(t *testing.T) {
	for count := 1; count < ImageCompletionTarget; count++ {
		refs := make([]string, count)
		for i := range refs {
			refs[i] = "https://example.com/" + strings.Repeat("x", i+1) + ".png"
		}
		input := map[string]any{"references": refs, "gallery_index": count + 1}
		first := imageCompletionPrompt(input)
		if !strings.Contains(first, "BENEFIT HERO") {
			t.Fatalf("%d references did not start with a hero", count)
		}
		for _, required := range []string{"portrait 3:4", "Russian headline", "TOP LEFT", "selling points", "reference", "NOT a grid", "Do not add prices", "purchase/call-to-action", "Дизайн в деталях", "Change camera position, layout and scene"} {
			if !strings.Contains(first, required) {
				t.Fatalf("missing marketing/output constraint: %s", required)
			}
		}
		if strings.Contains(first, "Do not add text") {
			t.Fatal("legacy text ban remains in marketing prompt")
		}
		if count < 7 {
			input["gallery_index"] = count + 2
			second := imageCompletionPrompt(input)
			if !strings.Contains(second, "USE-CASE SCENE") || second == first {
				t.Fatal("second missing image does not have a different creative theme")
			}
		}
	}
}

func TestPortraitCompletionRejectsKnownUnsupportedModel(t *testing.T) {
	for _, purpose := range []string{"gallery_complete", "main_3_4"} {
		if err := validateAIImageOutputModel(purpose, "gpt-image-1.5"); err == nil {
			t.Fatal("unsupported exact portrait model accepted", purpose)
		}
		if err := validateAIImageOutputModel(purpose, "gpt-image-2"); err != nil {
			t.Fatal(err)
		}
	}
	if err := validateAIImageOutputModel("", "gpt-image-1"); err != nil {
		t.Fatal("ordinary square image request changed", err)
	}
}
