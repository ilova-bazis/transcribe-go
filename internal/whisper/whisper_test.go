package whisper

import "testing"

func TestValidateModelLanguageRejectsEnglishOnlyForTajik(t *testing.T) {
	err := ValidateModelLanguage("ggml-medium.en.bin", "tg", false)
	if err == nil {
		t.Fatal("expected english-only model rejection for tg")
	}
}

func TestValidateModelLanguageRejectsEnglishOnlyForAuto(t *testing.T) {
	err := ValidateModelLanguage("ggml-medium.en.bin", "", true)
	if err == nil {
		t.Fatal("expected english-only model rejection for auto mode")
	}
}

func TestValidateModelLanguageAllowsEnglishOnlyForEnglish(t *testing.T) {
	if err := ValidateModelLanguage("ggml-medium.en.bin", "en", false); err != nil {
		t.Fatalf("ValidateModelLanguage() error = %v, want nil", err)
	}
}

func TestModelVariantUsesNormalizedKnownModel(t *testing.T) {
	if got := ModelVariant("large", "/tmp/ignored.bin"); got != "large-v3" {
		t.Fatalf("ModelVariant() = %q, want %q", got, "large-v3")
	}
}

func TestModelVariantUsesFileNameForDirectPath(t *testing.T) {
	if got := ModelVariant("/tmp/custom-model.bin", "/tmp/custom-model.bin"); got != "custom-model" {
		t.Fatalf("ModelVariant() = %q, want %q", got, "custom-model")
	}
}
