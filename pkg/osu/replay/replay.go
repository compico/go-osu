// Package replay reads .osr replay files.
package replay

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"unsafe"

	"github.com/compico/go-osu/pkg/osu"
)

// Keys is the bit mask of the pressed keys of a frame.
type Keys int32

const (
	M1    Keys = 1 << 0
	M2    Keys = 1 << 1
	K1    Keys = 1 << 2 // always set together with M1
	K2    Keys = 1 << 3 // always set together with M2
	Smoke Keys = 1 << 4
)

// Pressed reports whether any of the keys in k is held.
func (k Keys) Pressed(of Keys) bool { return k&of != 0 }

// Click reports whether a main key (a left or right click) is held.
func (k Keys) Click() bool { return k&(M1|M2|K1|K2) != 0 }

// Frame is one sample of the cursor.
type Frame struct {
	Time  int32 // ms since the start of the replay data, the sum of the deltas
	Delta int32 // ms since the previous frame; can be negative
	X, Y  float32
	Keys  Keys
}

// LifeBarPoint is a sample of the life bar.
type LifeBarPoint struct {
	Time int32
	Life float32
}

// Replay is a parsed .osr file. The score part is what scores.db keeps too.
type Replay struct {
	osu.Score
	LifeBar []LifeBarPoint
	Frames  []Frame
	// Seed is the random seed of the score, from the last frame of the data.
	Seed int32
}

const seedMarker = -12345

// Unmarshal reads a replay file.
func Unmarshal(filepath string, r *Replay) error {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return err
	}
	return UnmarshalData(data, r)
}

// UnmarshalData reads a replay from the bytes of an .osr file. The data is
// not changed or kept.
func UnmarshalData(data []byte, r *Replay) error {
	*r = Replay{}
	d := reader{data: data}

	r.Mode = osu.GameMode(d.byte())
	r.Version = d.int()
	r.BeatmapMD5 = d.string()
	r.PlayerName = d.string()
	r.ReplayMD5 = d.string()
	r.Count300 = d.ushort()
	r.Count100 = d.ushort()
	r.Count50 = d.ushort()
	r.CountGeki = d.ushort()
	r.CountKatu = d.ushort()
	r.CountMiss = d.ushort()
	r.Score.Score = d.int()
	r.MaxCombo = d.ushort()
	r.PerfectCombo = d.byte() != 0
	r.Mods = osu.Mod(d.int())
	life := d.string()
	r.Timestamp = d.long()
	n := d.int()
	if d.err != nil {
		return d.err
	}
	if n < 0 {
		return fmt.Errorf("replay: negative size of the data %d", n)
	}
	packed := d.take(int(n))
	if d.err != nil {
		return d.err
	}

	// The tail: the online score id (4 bytes in the oldest files), and the
	// accuracy of Target Practice. Files that end early are not an error.
	switch rest := len(data) - d.pos; {
	case rest >= 8:
		r.OnlineScoreID = d.long()
	case rest >= 4:
		r.OnlineScoreID = int64(d.int())
	}
	if r.Mods&osu.ModTargetPractice != 0 && len(data)-d.pos >= 8 {
		r.TargetPracticeAccuracy = d.double()
	}

	r.LifeBar = parseLifeBar(life)

	if n == 0 {
		return nil
	}
	text, err := lzmaDecode(packed)
	if err != nil {
		return err
	}
	return r.parseFrames(text)
}

func parseLifeBar(s string) []LifeBarPoint {
	var out []LifeBarPoint
	for len(s) > 0 {
		item := s
		s = ""
		for i := 0; i < len(item); i++ {
			if item[i] == ',' {
				item, s = item[:i], item[i+1:]
				break
			}
		}
		bar := -1
		for i := 0; i < len(item); i++ {
			if item[i] == '|' {
				bar = i
				break
			}
		}
		if bar < 0 {
			continue
		}
		t, err1 := strconv.ParseFloat(item[:bar], 64)
		l, err2 := strconv.ParseFloat(item[bar+1:], 32)
		if err1 != nil || err2 != nil {
			continue
		}
		out = append(out, LifeBarPoint{Time: int32(t), Life: float32(l)})
	}
	return out
}

func (r *Replay) parseFrames(text []byte) error {
	// One frame is about 14 bytes.
	r.Frames = make([]Frame, 0, len(text)/12)
	var t int32
	for pos := 0; pos < len(text); {
		end := pos
		for end < len(text) && text[end] != ',' {
			end++
		}
		item := text[pos:end]
		pos = end + 1
		if len(item) == 0 {
			continue
		}

		var f [4]string
		part := 0
		start := 0
		for i := 0; i <= len(item); i++ {
			if i == len(item) || item[i] == '|' {
				if part >= 4 {
					return fmt.Errorf("replay: frame %d has too many fields", len(r.Frames))
				}
				if i > start {
					f[part] = unsafe.String(&item[start], i-start)
				}
				part++
				start = i + 1
			}
		}
		if part != 4 {
			return fmt.Errorf("replay: frame %d has %d fields", len(r.Frames), part)
		}

		w, err := strconv.ParseInt(f[0], 10, 32)
		if err != nil {
			return fmt.Errorf("replay: frame %d: %w", len(r.Frames), err)
		}
		if w == seedMarker {
			seed, err := strconv.ParseInt(f[3], 10, 32)
			if err != nil {
				return fmt.Errorf("replay: seed: %w", err)
			}
			r.Seed = int32(seed)
			continue
		}
		x, err := strconv.ParseFloat(f[1], 32)
		if err != nil {
			return fmt.Errorf("replay: frame %d: %w", len(r.Frames), err)
		}
		y, err := strconv.ParseFloat(f[2], 32)
		if err != nil {
			return fmt.Errorf("replay: frame %d: %w", len(r.Frames), err)
		}
		z, err := strconv.ParseInt(f[3], 10, 32)
		if err != nil {
			return fmt.Errorf("replay: frame %d: %w", len(r.Frames), err)
		}
		t += int32(w)
		r.Frames = append(r.Frames, Frame{Time: t, Delta: int32(w), X: float32(x), Y: float32(y), Keys: Keys(z)})
	}
	return nil
}

// reader reads the little endian header. The first error is kept and every
// read after it returns zero values.
type reader struct {
	err  error
	data []byte
	pos  int
}

func (d *reader) take(n int) []byte {
	if d.err != nil {
		return nil
	}
	if n < 0 || n > len(d.data)-d.pos {
		d.err = io.ErrUnexpectedEOF
		return nil
	}
	b := d.data[d.pos : d.pos+n]
	d.pos += n
	return b
}

func (d *reader) byte() byte {
	if b := d.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (d *reader) ushort() uint16 {
	if b := d.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (d *reader) int() int32 {
	if b := d.take(4); b != nil {
		return int32(binary.LittleEndian.Uint32(b))
	}
	return 0
}

func (d *reader) long() int64 {
	if b := d.take(8); b != nil {
		return int64(binary.LittleEndian.Uint64(b))
	}
	return 0
}

func (d *reader) double() float64 {
	if b := d.take(8); b != nil {
		return math.Float64frombits(binary.LittleEndian.Uint64(b))
	}
	return 0
}

func (d *reader) uleb128() uint64 {
	var v uint64
	for shift := uint(0); shift < 64; shift += 7 {
		b := d.byte()
		if d.err != nil {
			return 0
		}
		v |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return v
		}
	}
	d.err = errors.New("replay: invalid length of a string")
	return 0
}

func (d *reader) string() string {
	switch marker := d.byte(); {
	case d.err != nil || marker == 0:
		return ""
	case marker != 0x0b:
		d.err = fmt.Errorf("replay: unexpected string marker %#x", marker)
		return ""
	}
	n := d.uleb128()
	if d.err != nil {
		return ""
	}
	if n > uint64(len(d.data)-d.pos) {
		d.err = io.ErrUnexpectedEOF
		return ""
	}
	return string(d.take(int(n)))
}
