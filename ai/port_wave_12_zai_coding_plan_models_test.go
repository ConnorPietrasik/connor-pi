package ai

import (
	"reflect"
	"testing"
)

func assertGeneratedModelCost(t *testing.T, model *GeneratedModel, want ModelCost) {
	t.Helper()
	got := model.ToModel().CostRates()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s/%s cost = %+v, want %+v", model.Provider, model.ID, got, want)
	}
}
