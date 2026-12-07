package database

import (
	"testing"

	"github.com/compico/go-osu/pkg/osu"
)

func emptyOsuDB() []byte {
	var w writer
	w.int(20201010) // version
	w.int(3)        // folders
	w.byte(1)       // account unlocked
	w.double(0)     // date unlocked
	w.string("compico")
	w.int(0) // beatmaps
	w.int(1) // permissions
	return w.Bytes()
}

func TestUnmarshalDataEmpty(t *testing.T) {
	var db osu.Database
	if err := UnmarshalData(emptyOsuDB(), &db); err != nil {
		t.Fatal(err)
	}
	if db.Version != 20201010 || db.PlayerName != "compico" || db.FolderCount != 3 || db.Permissions != 1 || len(db.Beatmaps) != 0 {
		t.Errorf("got %+v", db)
	}
}

// A truncated osu!.db is an error at every length, never a panic.
func TestUnmarshalDataTruncated(t *testing.T) {
	data := emptyOsuDB()
	for n := 0; n < len(data); n++ {
		var db osu.Database
		if err := UnmarshalData(data[:n], &db); err == nil {
			t.Fatalf("%d of %d bytes: no error", n, len(data))
		}
	}
}

func TestUnmarshalDataBadCount(t *testing.T) {
	var w writer
	w.int(20201010)
	w.int(3)
	w.byte(1)
	w.double(0)
	w.string("compico")
	w.int(1 << 30) // beatmaps, more than the data can hold
	var db osu.Database
	if err := UnmarshalData(w.Bytes(), &db); err == nil {
		t.Error("no error")
	}
}
