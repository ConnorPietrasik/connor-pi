package ai

import ()

func classifierTestModel(provider, id string) *ClassifierModel {
	return &ClassifierModel{ID: id, Name: id, API: "test-classifier", Provider: provider, BaseURL: "https://example.test/v1", Input: []string{"text"}, ContextWindow: 1000}
}

func classifierTestContext() ClassifierContext {
	return ClassifierContext{State: JsonObject{"text": "yes"}, Questions: ClassifierQuestions{{ID: "approved", Question: ClassifierBoolQuestion{Instructions: "Does this express approval?", Criteria: ClassifierBoolCriteria{True: "Approval", False: "No approval"}}}}}
}
