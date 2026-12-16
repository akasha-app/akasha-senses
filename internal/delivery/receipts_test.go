package delivery

import "testing"

func TestCompletedReplayMayOmitProcessedCount(t *testing.T) {
	data := []byte("{\"key\":\"md:one\",\"version\":1,\"applied\":false}\n{\"method\":\"lexical\",\"version\":1,\"created\":0,\"pending\":0}\n")
	if _, _, err := receipts(data, "md:one", "lexical"); err != nil {
		t.Fatal(err)
	}
}

func TestAssociationMustCompleteTheRegisteredVersion(t *testing.T) {
	for _, summary := range []string{
		`{"method":"lexical","version":1,"created":0,"pending":0}`,
		`{"method":"lexical","version":2,"created":0,"pending":1}`,
		`{"method":"lexical","version":2,"created":-1,"pending":0}`,
	} {
		data := []byte("{\"key\":\"md:one\",\"version\":2,\"applied\":true}\n" + summary + "\n")
		if _, _, err := receipts(data, "md:one", "lexical"); err == nil {
			t.Fatalf("accepted unfinished/inconsistent association: %s", summary)
		}
	}
}
