package screening

import (
	"encoding/json"
	"github.com/akasha-app/akasha-senses/internal/model"
	"testing"
)

func TestSupportReferencesCannotInventCrossOrCircularEvidence(t *testing.T) {
	request := model.Request{Version: 2, Documents: []model.InputDocument{{ID: "doc", Targets: []string{"one", "two"}, Blocks: []model.InputBlock{{ID: "one"}, {ID: "two"}, {ID: "context"}}}}}
	for _, test := range []struct {
		name     string
		one, two []string
		valid    bool
	}{
		{"self-contained", nil, nil, true},
		{"context", []string{"context"}, nil, true},
		{"self", []string{"one"}, nil, false},
		{"unknown-or-other-document", []string{"foreign"}, nil, false},
		{"duplicate", []string{"context", "context"}, nil, false},
		{"cycle", []string{"two"}, []string{"one"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := model.Response{Version: 2, Documents: []model.DocumentResult{{ID: "doc", Decisions: []model.Decision{{Target: "one", Decision: "keep", Support: test.one, Reason: "useful_context"}, {Target: "two", Decision: "keep", Support: test.two, Reason: "useful_context"}}}}}
			data, _ := json.Marshal(response)
			var result model.Response
			err := Validate(data, request, 65536, &result)
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v error=%v", test.valid, err)
			}
		})
	}
}
