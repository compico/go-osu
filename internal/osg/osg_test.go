package osg

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func sample(n int) []byte {
	le := binary.LittleEndian
	b := make([]byte, headerSize+n*eventSize+finalSize)
	le.PutUint32(b[0:], 20251128)
	le.PutUint32(b[4:], uint32(n+1))
	le.PutUint32(b[8:], 177)
	b[15] = 1
	for i := 0; i < n; i++ {
		e := b[headerSize+i*eventSize:]
		le.PutUint32(e[0:], uint32(100*(i+1)))
		le.PutUint16(e[4:], uint16(i+1))
		le.PutUint16(e[6:], uint16(i+1))
		le.PutUint16(e[9:], 190)
		le.PutUint32(e[12:], uint32(426+200*i))
		le.PutUint16(e[17:], uint16(i+1))
		le.PutUint16(e[19:], 2)
		le.PutUint16(e[21:], 3)
		le.PutUint16(e[23:], 4)
		le.PutUint16(e[25:], 5)
		le.PutUint16(e[27:], 6)
	}
	f := b[headerSize+n*eventSize:]
	le.PutUint32(f[0:], 795040)
	le.PutUint16(f[4:], 152)
	le.PutUint16(f[6:], 57)
	le.PutUint16(f[9:], 166)
	return b
}

func TestUnmarshalData(t *testing.T) {
	var f File
	if err := UnmarshalData(sample(3), &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != 20251128 || f.Count != 4 || f.HeaderUnknown != 177 || f.HeaderRest[3] != 1 {
		t.Fatalf("header %+v", f)
	}
	if len(f.Events) != 3 {
		t.Fatal(len(f.Events))
	}
	e := f.Events[2]
	want := Event{300, 3, 3, 190, 826, 3, 2, 3, 4, 5, 6}
	if e != want {
		t.Fatalf("%+v, want %+v", e, want)
	}
	if f.Final != (Final{795040, 152, 57, 166}) {
		t.Fatalf("%+v", f.Final)
	}
}

func TestNoEvents(t *testing.T) {
	var f File
	if err := UnmarshalData(sample(0), &f); err != nil || len(f.Events) != 0 || f.Final.Score != 795040 {
		t.Fatalf("%v %+v", err, f)
	}
}

func TestBadInput(t *testing.T) {
	good := sample(2)
	var f File
	for n := 0; n < len(good); n++ {
		if err := UnmarshalData(good[:n], &f); err == nil {
			t.Fatalf("prefix %d: no error", n)
		}
	}
	if err := UnmarshalData(append(sample(2), 0), &f); err == nil {
		t.Fatal("extra byte")
	}
	bad := sample(2)
	bad[4] = 9
	if err := UnmarshalData(bad, &f); err == nil {
		t.Fatal("wrong count")
	}
	if err := Unmarshal(filepath.Join(t.TempDir(), "none.osg"), &f); err == nil {
		t.Fatal("missing file")
	}
}

// OSU_OSG is the path of a real file; its totals must match OSU_OSG_SCORE.
func TestRealFile(t *testing.T) {
	p := os.Getenv("OSU_OSG")
	if p == "" {
		t.Skip("OSU_OSG is not set")
	}
	var f File
	if err := Unmarshal(p, &f); err != nil {
		t.Fatal(err)
	}
	last := f.Events[len(f.Events)-1]
	t.Logf("%d events, final %+v, last %+v", len(f.Events), f.Final, last)
	if f.Final.Score < last.Score {
		t.Fatal("final score is below the last event")
	}
	for i := 1; i < len(f.Events); i++ {
		if f.Events[i].Time < f.Events[i-1].Time {
			t.Fatalf("event %d goes back in time", i)
		}
	}
}

// An older version of the game writes events of 45 bytes.
func TestOldEventSize(t *testing.T) {
	le := binary.LittleEndian
	const size = 45
	b := make([]byte, headerSize+2*size+finalSize+16)
	le.PutUint32(b[0:], 20260101)
	le.PutUint32(b[4:], 3)
	for i := 0; i < 2; i++ {
		e := b[headerSize+i*size:]
		le.PutUint32(e[0:], uint32(100*(i+1)))
		le.PutUint16(e[4:], uint16(i+1))
		le.PutUint16(e[6:], uint16(i+1))
		le.PutUint32(e[28:], uint32(5000+100*i))
		le.PutUint16(e[33:], uint16(i+1))
		le.PutUint16(e[43:], 7)
	}
	var f File
	if err := UnmarshalData(b, &f); err != nil {
		t.Fatal(err)
	}
	e := f.Events[1]
	if len(f.Events) != 2 || e.Time != 5100 || e.Count300 != 2 || e.CountMiss != 7 || e.Score != 200 {
		t.Fatalf("%+v", f.Events)
	}
}
