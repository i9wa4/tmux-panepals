package workspace

import (
	"encoding/json"
	"os"
	"testing"
)

func TestHomePrefixLabels(t *testing.T) {
	data, err := os.ReadFile("testdata/home-prefix-labels.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors [][3]string
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	for _, vector := range vectors {
		home, root, want := vector[0], vector[1], vector[2]
		if got, err := DirectoryName(root, home); err != nil || got != want {
			t.Errorf("DirectoryName(%q, %q) = %q, %v; want %q", root, home, got, err, want)
		}
	}
	if _, err := DirectoryName("~", "/home/\xff"); err == nil {
		t.Error("accepted invalid UTF-8 HOME initial")
	}
}
