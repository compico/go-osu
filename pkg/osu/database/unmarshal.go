package database

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"unsafe"

	"github.com/compico/go-osu/pkg/osu"
)

// decoder reads the game's binary types from data. The first read that does not
// fit the data sets err, and every read after it returns a zero value, so a
// truncated or corrupt file is an error, not a panic: check err when done.
type decoder struct {
	err  error
	data []byte
	pos  int
}

func newDecoder(data []byte) *decoder {
	return &decoder{
		data: data,
	}
}

// fail records the first error.
func (d *decoder) fail(format string, args ...any) {
	if d.err == nil {
		d.err = fmt.Errorf(format, args...)
	}
}

// take returns the next n bytes, or nil if there are fewer.
func (d *decoder) take(n int) []byte {
	if d.err != nil {
		return nil
	}
	if n < 0 || n > len(d.data)-d.pos {
		d.fail("unexpected end of data at byte %d: %w", d.pos, io.ErrUnexpectedEOF)
		return nil
	}
	b := d.data[d.pos : d.pos+n]
	d.pos += n
	return b
}

// count reads the number of items that follow, each at least minItemSize bytes,
// and fails if the data cannot hold that many: a corrupt count must not become
// a huge allocation.
func (d *decoder) count(minItemSize int) int {
	n := int(d.decodeInt())
	if d.err != nil {
		return 0
	}
	if n < 0 || n > (len(d.data)-d.pos)/minItemSize {
		d.fail("invalid number of items %d at byte %d", n, d.pos)
		return 0
	}
	return n
}

// Unmarshal reads osu!.db.
func Unmarshal(filepath string, database *osu.Database) error {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return fmt.Errorf("cannot read file: %w", err)
	}

	return UnmarshalData(data, database)
}

// UnmarshalData reads the content of osu!.db. Strings of the result point into
// data: it must not change while the result is in use.
func UnmarshalData(data []byte, database *osu.Database) error {
	d := newDecoder(data)

	database.Version = d.decodeInt()
	database.FolderCount = d.decodeInt()
	database.AccountUnlocked = d.decodeBoolean()
	database.DateUnlocked = d.decodeDouble()
	database.PlayerName = d.decodeString()
	database.NumberOfBeatmaps = int32(d.count(minDatabaseBeatmapSize))
	database.Beatmaps = make([]osu.DatabaseBeatmap, database.NumberOfBeatmaps)

	for i := range database.Beatmaps {
		if d.err != nil {
			break
		}
		bm := &database.Beatmaps[i]

		bm.ArtistName = d.decodeString()
		bm.ArtistNameUni = d.decodeString()
		bm.SongTitle = d.decodeString()
		bm.SongTitleUni = d.decodeString()
		bm.CreatorName = d.decodeString()
		bm.Difficulty = d.decodeString()
		bm.AudioFileName = d.decodeString()
		bm.MD5Hash = d.decodeString()
		bm.NameOfTheOsuFile = d.decodeString()
		bm.RankedStatus = d.decodeByte()
		bm.NumberOfHitcircles = d.decodeShort()
		bm.NumberOfSliders = d.decodeShort()
		bm.NumberOfSpinners = d.decodeShort()
		bm.LastModification = d.decodeLong()
		bm.ApproachRate = d.decodeSingle()
		bm.CircleSize = d.decodeSingle()
		bm.HPDrain = d.decodeSingle()
		bm.OverallDifficulty = d.decodeSingle()
		bm.SliderVelocity = d.decodeDouble()
		bm.OsuModeStars = d.decodePairsIntFloat()
		bm.TaikoModeStars = d.decodePairsIntFloat()
		bm.CTBModeStars = d.decodePairsIntFloat()
		bm.ManiaModeStars = d.decodePairsIntFloat()
		bm.DrainTime = d.decodeInt()
		bm.TotalTime = d.decodeInt()
		bm.PreviewAudioTime = d.decodeInt()
		bm.TimingPoints = d.decodeTimingPoints()
		bm.BeatmapID = d.decodeInt()
		bm.BeatmapSetID = d.decodeInt()
		bm.ThreadID = d.decodeInt()
		bm.GradeAchievedOsu = d.decodeByte()
		bm.GradeAchievedTaiko = d.decodeByte()
		bm.GradeAchievedCTB = d.decodeByte()
		bm.GradeAchievedMania = d.decodeByte()
		bm.LocalOffset = d.decodeShort()
		bm.StackLeniency = d.decodeSingle()
		bm.Mode = d.decodeByte()
		bm.SongSource = d.decodeString()
		bm.SongTags = d.decodeString()
		bm.OnlineOffset = d.decodeShort()
		bm.TitleFont = d.decodeString()
		bm.Unplayed = d.decodeBoolean()
		bm.LastPlay = d.decodeLong()
		bm.IsOsz2 = d.decodeBoolean()
		bm.FolderName = d.decodeString()
		bm.LastCheckedOsuRepo = d.decodeLong()
		bm.IgnoreSound = d.decodeBoolean()
		bm.IgnoreSkin = d.decodeBoolean()
		bm.DisableStoryboard = d.decodeBoolean()
		bm.DisableVideo = d.decodeBoolean()
		bm.VisualOverride = d.decodeBoolean()
		bm.LastModificationTime = d.decodeInt()
		bm.ManiaScrollSpeed = d.decodeByte()
	}

	database.Permissions = d.decodeInt()

	if d.err != nil {
		return fmt.Errorf("osu!.db: %w", d.err)
	}
	return nil
}

// minDatabaseBeatmapSize is a lower bound of the size of a beatmap in osu!.db,
// for the check of its count only.
const minDatabaseBeatmapSize = 1

func (d *decoder) decodeByte() byte {
	b := d.take(1)
	if b == nil {
		return 0
	}
	return b[0]
}

func (d *decoder) decodeBoolean() bool {
	return d.decodeByte() == 1
}

func (d *decoder) decodeShort() int16 {
	return int16(d.decodeUShort())
}

func (d *decoder) decodeUShort() uint16 {
	b := d.take(2)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}

func (d *decoder) decodeInt() int32 {
	b := d.take(4)
	if b == nil {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b))
}

func (d *decoder) decodeLong() int64 {
	b := d.take(8)
	if b == nil {
		return 0
	}
	return int64(binary.LittleEndian.Uint64(b))
}

func (d *decoder) decodeSingle() float32 {
	b := d.take(4)
	if b == nil {
		return 0
	}
	return math.Float32frombits(binary.LittleEndian.Uint32(b))
}

func (d *decoder) decodeDouble() float64 {
	b := d.take(8)
	if b == nil {
		return 0
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b))
}

func (d *decoder) decodeULEB128() uint64 {
	var result uint64
	var shift uint

	for {
		if d.err != nil {
			return 0
		}
		if shift > 63 {
			d.fail("variable length integer is too long at byte %d", d.pos)
			return 0
		}
		b := d.decodeByte()
		result |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			break
		}
		shift += 7
	}

	return result
}

func (d *decoder) decodeString() string {
	if d.decodeByte() != 0x0b {
		return ""
	}
	size := d.decodeULEB128()
	if d.err != nil {
		return ""
	}
	if size > uint64(len(d.data)-d.pos) {
		d.fail("string of %d bytes at byte %d does not fit the data: %w", size, d.pos, io.ErrUnexpectedEOF)
		return ""
	}
	b := d.take(int(size))
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(&b[0], len(b))
}

func (d *decoder) decodeTimingPoints() []osu.DatabaseTimingPoint {
	n := d.count(timingPointSize)
	tp := make([]osu.DatabaseTimingPoint, n)

	for i := range tp {
		tp[i] = d.decodeTimingPoint()
	}

	return tp
}

func (d *decoder) decodeTimingPoint() osu.DatabaseTimingPoint {
	return osu.DatabaseTimingPoint{
		BeatLength: d.decodeDouble(),
		TimeOffset: d.decodeDouble(),
		Inherited:  d.decodeBoolean() == false,
	}
}

func (d *decoder) decodePairIntFloat() osu.PairIntFloat {
	if d.decodeByte() != 0x08 {
		return osu.PairIntFloat{}
	}

	i := d.decodeInt()

	if d.decodeByte() != 0x0C {
		return osu.PairIntFloat{}
	}

	f := d.decodeSingle()

	return osu.PairIntFloat{
		Int:   i,
		Float: f,
	}
}

func (d *decoder) decodePairsIntFloat() []osu.PairIntFloat {
	n := d.count(pairIntFloatSize)
	pairs := make([]osu.PairIntFloat, n)

	for i := range pairs {
		pairs[i] = d.decodePairIntFloat()
	}

	return pairs
}

// Sizes of a timing point and of a pair of an int and a float, in bytes, for the
// check of the counts only.
const (
	timingPointSize  = 17
	pairIntFloatSize = 10
)
