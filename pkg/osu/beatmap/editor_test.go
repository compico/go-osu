package beatmap

import (
	"testing"

	"github.com/compico/go-osu/pkg/osu"
)

// VelocityPresets is a key of [Editor] that some editors write; it is not used.
func TestUnmarshalEditorVelocityPresets(t *testing.T) {
	raw := []byte("osu file format v14\n\n[Editor]\nDistanceSpacing: 1.2\nBeatDivisor: 4\nVelocityPresets: 0.75,1,1.5\nGridSize: 8\n\n[General]\nMode: 0\n")
	bm := new(osu.Beatmap)
	if err := Unmarshal(raw, bm); err != nil {
		t.Fatal(err)
	}
	if bm.GridSize != 8 || bm.BeatDivisor != 4 {
		t.Errorf("editor: %+v", bm)
	}
}
