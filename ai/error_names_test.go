package ai

import (
	"errors"
	"testing"
)

// models-error.ts:10: the constructor sets `name` to the class name, so an error a caller receives reports "ModelsError". Go reads it through Name() on the concrete class (D103: the inherited name is Name()). The constructor also keeps its other arguments: ModelsError appends its cause's detail to the message and keeps the cause (Unwrap, as D103 maps `cause`).
func TestModelsErrorCarriesItsPiName(t *testing.T) {
	cause := errors.New("socket closed")
	models, ok := errors.AsType[*ModelsError](NewModelsError(ModelsErrorProvider, "provider failed", cause))
	if !ok || models.Name() != "ModelsError" {
		t.Fatalf("ModelsError name = %v (ok=%v)", models, ok)
	}
	if models.Error() != "provider failed: socket closed" || models.Code != ModelsErrorProvider || !errors.Is(models, cause) {
		t.Fatalf("ModelsError message=%q code=%q cause kept=%v", models.Error(), models.Code, errors.Is(models, cause))
	}
}
