// Package osg reads the .osg files that osu! stable keeps next to a replay
// (Data/r/<beatmap md5>-<time>.osg, the same name as the .osr of the score).
//
// It is a tool for tests, not a feature: the file holds the result of the play
// as the game counted it, so a simulation of a replay is checked against it. It
// is internal on purpose, and is not part of the pkg module.
//
// The format is not documented; this is what was found by comparing a file
// with its replay. The file is a header, a list of fixed size events (one for
// each judgement of the play, in time order) and a short final record:
//
//	header, 25 bytes
//	  int32   version (a date, 20251128)
//	  int32   number of records, the events and the final record
//	  int32   unknown (177 in the file that was examined)
//	  13 bytes unknown (0x00000001 followed by zeros)
//	event, 29 bytes, little endian
//	  uint32  score after the event
//	  uint16  max combo
//	  uint16  combo
//	  byte    0
//	  uint16  unknown (76..200, changes by a few units per event)
//	  byte    0
//	  uint32  time of the event in ms
//	  byte    0
//	  uint16  count of 300 | uint16 100 | uint16 50
//	  uint16  geki | uint16 katu | uint16 miss
//	final record, 12 bytes: the first 12 bytes of an event, the final state
//
// The final score, combo and counts equal the ones in the .osr.
package osg

import (
	"encoding/binary"
	"fmt"
	"os"
)

const (
	headerSize = 25
	eventSize  = 29
	finalSize  = 12
)

// Event is the state of the play after one judgement.
type Event struct {
	Score    uint32
	MaxCombo uint16
	Combo    uint16
	// Unknown is a value of the event that is not decoded yet.
	Unknown uint16
	// Time is in ms of the map.
	Time uint32

	// Counts so far.
	Count300  uint16
	Count100  uint16
	Count50   uint16
	CountGeki uint16
	CountKatu uint16
	CountMiss uint16
}

// Final is the state at the end of the play.
type Final struct {
	Score    uint32
	MaxCombo uint16
	Combo    uint16
	Unknown  uint16
}

// File is a parsed .osg file.
type File struct {
	Version int32
	// Count is the number of records the header declares.
	Count int32
	// HeaderUnknown is the third int of the header.
	HeaderUnknown int32
	// HeaderRest is the rest of the header, not decoded.
	HeaderRest [13]byte

	Events []Event
	Final  Final
}

// Unmarshal reads an .osg file.
func Unmarshal(filepath string, f *File) error {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return err
	}
	return UnmarshalData(data, f)
}

// UnmarshalData reads an .osg file from its bytes.
func UnmarshalData(data []byte, f *File) error {
	*f = File{}
	if len(data) < headerSize+finalSize {
		return fmt.Errorf("osg: %d bytes are too few", len(data))
	}
	f.Version = int32(binary.LittleEndian.Uint32(data[0:]))
	f.Count = int32(binary.LittleEndian.Uint32(data[4:]))
	f.HeaderUnknown = int32(binary.LittleEndian.Uint32(data[8:]))
	copy(f.HeaderRest[:], data[12:headerSize])

	body := data[headerSize:]
	n := (len(body) - finalSize) / eventSize
	if len(body) != n*eventSize+finalSize {
		return fmt.Errorf("osg: the %d bytes after the header are not events of %d bytes and a final record of %d", len(body), eventSize, finalSize)
	}
	if int64(f.Count) != int64(n)+1 {
		return fmt.Errorf("osg: the header declares %d records, the data has %d", f.Count, n+1)
	}

	f.Events = make([]Event, n)
	for i := range f.Events {
		b := body[i*eventSize:]
		f.Events[i] = Event{
			Score:     binary.LittleEndian.Uint32(b[0:]),
			MaxCombo:  binary.LittleEndian.Uint16(b[4:]),
			Combo:     binary.LittleEndian.Uint16(b[6:]),
			Unknown:   binary.LittleEndian.Uint16(b[9:]),
			Time:      binary.LittleEndian.Uint32(b[12:]),
			Count300:  binary.LittleEndian.Uint16(b[17:]),
			Count100:  binary.LittleEndian.Uint16(b[19:]),
			Count50:   binary.LittleEndian.Uint16(b[21:]),
			CountGeki: binary.LittleEndian.Uint16(b[23:]),
			CountKatu: binary.LittleEndian.Uint16(b[25:]),
			CountMiss: binary.LittleEndian.Uint16(b[27:]),
		}
	}
	b := body[n*eventSize:]
	f.Final = Final{
		Score:    binary.LittleEndian.Uint32(b[0:]),
		MaxCombo: binary.LittleEndian.Uint16(b[4:]),
		Combo:    binary.LittleEndian.Uint16(b[6:]),
		Unknown:  binary.LittleEndian.Uint16(b[9:]),
	}
	return nil
}
