package folders

import "testing"

func TestBuildTree(t *testing.T) {
	pid1 := int64(1)
	pid10 := int64(10)
	all := []Folder{
		{ID: 1, ParentID: nil, Name: "Root"},
		{ID: 10, ParentID: &pid1, Name: "A"},
		{ID: 11, ParentID: &pid1, Name: "B"},
		{ID: 20, ParentID: &pid10, Name: "A1"},
	}
	got := BuildTree(all)
	if len(got) != 1 {
		t.Fatalf("expected 1 root, got %d", len(got))
	}
	if got[0].ID != 1 {
		t.Fatalf("expected root id=1, got %d", got[0].ID)
	}
	if len(got[0].Children) != 2 {
		t.Fatalf("expected 2 children under root, got %d", len(got[0].Children))
	}
}
