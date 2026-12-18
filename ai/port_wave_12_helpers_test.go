package ai

import (
	"reflect"
	"testing"
)

func assertThinkingLevelPresence(t *testing.T, model *GeneratedModel, want map[ModelThinkingLevel]*string) {
	t.Helper()
	for level, value := range want {
		got, present := model.ThinkingLevelMap[level]
		if !present || !reflect.DeepEqual(got, value) {
			t.Errorf("%s/%s thinkingLevelMap[%s] = %v (present=%t), want %v", model.Provider, model.ID, level, got, present, value)
		}
	}
}
