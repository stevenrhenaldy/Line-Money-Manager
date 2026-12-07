package textutil

import (
	"reflect"
	"testing"
)

func TestNormalizeTag(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"#Tokyo-Trip", "tokyo-trip"},
		{"  reimbursable ", "reimbursable"},
		{"東京 旅遊", "東京-旅遊"},
		{"###", ""},
		{"a/b!@#", "ab"},
	}
	for _, tc := range cases {
		if got := NormalizeTag(tc.in); got != tc.want {
			t.Errorf("NormalizeTag(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractHashtagsAndMerge(t *testing.T) {
	got := ExtractHashtags("Ramen #Tokyo-Trip #food #tokyo-trip and #日本旅遊! ignore foo#bar")
	want := []string{"tokyo-trip", "food", "日本旅遊"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractHashtags = %v, want %v", got, want)
	}

	merged := MergeTags([]string{"#Reimbursable", "food"}, "Lunch #Food #work_trip")
	wantMerged := []string{"reimbursable", "food", "work_trip"}
	if !reflect.DeepEqual(merged, wantMerged) {
		t.Fatalf("MergeTags = %v, want %v", merged, wantMerged)
	}
}
