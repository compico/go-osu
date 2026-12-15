package replaycheck

import (
	"reflect"
	"testing"
)

func TestSelect(t *testing.T) {
	items := []Item{
		{Name: "aaa-1"},
		{Name: "aaa-2"},
		{Name: "bbb-1"},
		{Name: "ccc-1"},
		{Name: "ddd-1", Failed: true, ErrKind: "x"},
		{Name: "ddd-2", Failed: true, ErrKind: "x"},
	}
	// one for every map first, and one error of every kind
	got := Select(items, 3, nil)
	want := []bool{true, false, true, true, true, false}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("limit 3: %v", got)
	}
	// room is left: the second replay of a map
	got = Select(items, 4, nil)
	want = []bool{true, true, true, true, true, false}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("limit 4: %v", got)
	}
	// excluded ones are skipped
	got = Select(items, 2, map[string]bool{"aaa-1": true, "ddd-1": true})
	want = []bool{false, true, true, false, false, true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("exclude: %v", got)
	}
	// 0 takes all
	got = Select(items, 0, nil)
	want = []bool{true, true, true, true, true, false}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("all: %v", got)
	}
}
