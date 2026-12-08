package database

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/compico/go-osu/pkg/osu"
)

// Lower bounds of the size of a beatmap's entry and of a score in scores.db,
// for the check of the counts only. A score is at least 52 bytes: the strings
// are one byte each when empty.
const (
	minScoresBeatmapSize = 5
	minScoreSize         = 52
)

// UnmarshalScores reads scores.db: the scores achieved on this machine.
func UnmarshalScores(filepath string, scores *osu.ScoresDatabase) error {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return fmt.Errorf("cannot read file: %w", err)
	}

	return UnmarshalScoresData(data, scores)
}

// UnmarshalScoresData reads the content of scores.db. Strings of the result
// are copies, data may change afterwards.
//
// The file is the version, the number of beatmaps, and for each beatmap its MD5
// hash and the number of its scores followed by the scores. A score is the
// header of a replay (.osr), see readScore.
func UnmarshalScoresData(data []byte, scores *osu.ScoresDatabase) error {
	r := &scoreReader{data: data}

	scores.Version = r.int()
	scores.NumberOfBeatmaps = int32(r.count(minScoresBeatmapSize))
	scores.Beatmaps = make([]osu.ScoresBeatmap, scores.NumberOfBeatmaps)

	for i := range scores.Beatmaps {
		if r.err != nil {
			break
		}
		bm := &scores.Beatmaps[i]

		bm.MD5Hash = r.string()
		bm.Scores = make([]osu.Score, r.count(minScoreSize))
		for j := range bm.Scores {
			if r.err != nil {
				break
			}
			r.readScore(&bm.Scores[j])
		}
	}

	if r.err != nil {
		return fmt.Errorf("scores.db: %w", r.err)
	}
	return nil
}

// readScore reads one score. It is the replay header of the .osr format, with
// the life bar always empty, the replay data replaced by a constant -1, and the
// online score ID after it.
func (r *scoreReader) readScore(s *osu.Score) {
	s.Mode = osu.GameMode(r.byte())
	s.Version = r.int()
	s.BeatmapMD5 = r.string()
	s.PlayerName = r.string()
	s.ReplayMD5 = r.string()
	s.Count300 = r.ushort()
	s.Count100 = r.ushort()
	s.Count50 = r.ushort()
	s.CountGeki = r.ushort()
	s.CountKatu = r.ushort()
	s.CountMiss = r.ushort()
	s.Score = r.int()
	s.MaxCombo = r.ushort()
	s.PerfectCombo = r.byte() == 1
	s.Mods = osu.Mod(r.int())
	_ = r.string() // the life bar: always empty here
	s.Timestamp = r.long()
	_ = r.int() // the replay data's length: always -1 here
	s.OnlineScoreID = r.long()
	if s.Mods&osu.ModTargetPractice != 0 {
		s.TargetPracticeAccuracy = r.double()
	}
}

// scoreReader reads the game's binary types from data, like the decoder of
// osu!.db, but a read that does not fit the data sets err and every read after
// it returns a zero value: scores.db is a file of the user, and a truncated or
// corrupt one is an error, not a panic or a read past the data.
type scoreReader struct {
	err  error
	data []byte
	pos  int
}

func (r *scoreReader) fail(format string, args ...any) {
	if r.err == nil {
		r.err = fmt.Errorf(format, args...)
	}
}

// take returns the next n bytes, or nil if there are fewer.
func (r *scoreReader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.data)-r.pos {
		r.fail("unexpected end of data at byte %d: %w", r.pos, io.ErrUnexpectedEOF)
		return nil
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b
}

// count reads the number of items that follow, each at least minItemSize bytes,
// and fails if the data cannot hold that many: a corrupt count must not become
// a huge allocation.
func (r *scoreReader) count(minItemSize int) int {
	n := int(r.int())
	if r.err != nil {
		return 0
	}
	if n < 0 || n > (len(r.data)-r.pos)/minItemSize {
		r.fail("invalid number of items %d at byte %d", n, r.pos)
		return 0
	}
	return n
}

func (r *scoreReader) byte() byte {
	b := r.take(1)
	if b == nil {
		return 0
	}
	return b[0]
}

func (r *scoreReader) ushort() uint16 {
	b := r.take(2)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}

func (r *scoreReader) int() int32 {
	b := r.take(4)
	if b == nil {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b))
}

func (r *scoreReader) long() int64 {
	b := r.take(8)
	if b == nil {
		return 0
	}
	return int64(binary.LittleEndian.Uint64(b))
}

func (r *scoreReader) double() float64 {
	b := r.take(8)
	if b == nil {
		return 0
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b))
}

// uleb128 reads a variable length integer.
func (r *scoreReader) uleb128() uint64 {
	var result uint64
	var shift uint

	for {
		if r.err != nil {
			return 0
		}
		if shift > 63 {
			r.fail("variable length integer is too long at byte %d", r.pos)
			return 0
		}
		b := r.byte()
		result |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			break
		}
		shift += 7
	}

	return result
}

// string reads a string: 0x00 for an empty one, or 0x0b, its length in bytes as
// a variable length integer and the bytes.
func (r *scoreReader) string() string {
	if r.byte() != 0x0b {
		return ""
	}
	size := r.uleb128()
	if r.err != nil {
		return ""
	}
	if size > uint64(len(r.data)-r.pos) {
		r.fail("string of %d bytes at byte %d does not fit the data: %w", size, r.pos, io.ErrUnexpectedEOF)
		return ""
	}
	return string(r.take(int(size)))
}
