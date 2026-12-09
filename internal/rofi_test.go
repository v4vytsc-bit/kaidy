package internal

import (
	"reflect"
	"testing"
)

func TestRofiBaseArgs(t *testing.T) {
	got := rofiBaseArgs("/tmp/selectanime.rasi", "-i", "-p", "Select Anime")
	want := []string{
		"-dmenu",
		"-normal-window",
		"-no-click-to-exit",
		"-theme",
		"/tmp/selectanime.rasi",
		"-i",
		"-p",
		"Select Anime",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rofiBaseArgs() = %v, want %v", got, want)
	}
}
