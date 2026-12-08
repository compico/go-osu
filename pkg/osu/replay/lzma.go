package replay

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// The replay data of an .osr file is a stream in the "LZMA alone" format: a
// 13 byte header (the properties byte lc/lp/pb, the dictionary size and the
// size of the data, or all ones when it is not known) and the range coded
// data. The standard library has no LZMA, and this is the part of the format
// that is needed to read it.

const (
	lzmaHeaderSize = 13
	lzmaUnknown    = ^uint64(0)

	// maxReplayData is the largest replay data that is decoded. A real replay
	// of an hour is a few megabytes; the limit is for a corrupt header.
	maxReplayData = 256 << 20

	lzmaProbBits   = 11
	lzmaProbInit   = 1 << (lzmaProbBits - 1)
	lzmaMoveBits   = 5
	lzmaTop        = 1 << 24
	lzmaStates     = 12
	lzmaPosBitsMax = 4
	lzmaLenToPos   = 4
	lzmaEndPosSlot = 14
	lzmaFullDist   = 1 << (lzmaEndPosSlot >> 1)
	lzmaAlignBits  = 4
	lzmaMatchMin   = 2
	lzmaLenLowBits = 3
	lzmaLenMidBits = 3
	lzmaLenHighBit = 8
)

var errLZMACorrupt = errors.New("lzma: corrupt data")

type lzmaLenDecoder struct {
	choice, choice2 uint16
	low             [1 << lzmaPosBitsMax][1 << lzmaLenLowBits]uint16
	mid             [1 << lzmaPosBitsMax][1 << lzmaLenMidBits]uint16
	high            [1 << lzmaLenHighBit]uint16
}

func (l *lzmaLenDecoder) init() {
	l.choice, l.choice2 = lzmaProbInit, lzmaProbInit
	for i := range l.low {
		fill(l.low[i][:])
		fill(l.mid[i][:])
	}
	fill(l.high[:])
}

func fill(p []uint16) {
	for i := range p {
		p[i] = lzmaProbInit
	}
}

// rangeDecoder is the range decoder of LZMA. A read past the end of the input
// sets err, and the decoding stops at the next check.
type rangeDecoder struct {
	in   []byte
	pos  int
	rng  uint32
	code uint32
	err  error
}

func (r *rangeDecoder) init(in []byte) error {
	if len(in) < 5 || in[0] != 0 {
		return errLZMACorrupt
	}
	r.in = in
	r.code = binary.BigEndian.Uint32(in[1:5])
	r.pos = 5
	r.rng = 0xFFFFFFFF
	if r.code == r.rng {
		return errLZMACorrupt
	}
	return nil
}

func (r *rangeDecoder) normalize() {
	if r.rng >= lzmaTop {
		return
	}
	if r.pos >= len(r.in) {
		r.err = errLZMACorrupt
		return
	}
	r.rng <<= 8
	r.code = r.code<<8 | uint32(r.in[r.pos])
	r.pos++
}

func (r *rangeDecoder) bit(p *uint16) uint32 {
	r.normalize()
	bound := (r.rng >> lzmaProbBits) * uint32(*p)
	if r.code < bound {
		r.rng = bound
		*p += (1<<lzmaProbBits - *p) >> lzmaMoveBits
		return 0
	}
	r.rng -= bound
	r.code -= bound
	*p -= *p >> lzmaMoveBits
	return 1
}

// direct reads n bits that are not modelled.
func (r *rangeDecoder) direct(n uint) uint32 {
	var v uint32
	for ; n > 0; n-- {
		r.normalize()
		r.rng >>= 1
		r.code -= r.rng
		t := 0 - (r.code >> 31)
		r.code += r.rng & t
		if r.code == r.rng {
			r.err = errLZMACorrupt
		}
		v = v<<1 + t + 1
	}
	return v
}

// tree reads n bits, the highest first, as the path in a binary tree of
// probabilities.
func (r *rangeDecoder) tree(probs []uint16, n uint) uint32 {
	m := uint32(1)
	for i := uint(0); i < n; i++ {
		m = m<<1 | r.bit(&probs[m])
	}
	return m - 1<<n
}

// reverseTree reads n bits, the lowest first. probs is indexed from 1 at its
// start, as the tree of the distance slots' special positions is.
func (r *rangeDecoder) reverseTree(probs []uint16, n uint) uint32 {
	m := uint32(1)
	var sym uint32
	for i := uint(0); i < n; i++ {
		b := r.bit(&probs[m])
		m = m<<1 | b
		sym |= b << i
	}
	return sym
}

func (l *lzmaLenDecoder) decode(r *rangeDecoder, posState uint32) uint32 {
	if r.bit(&l.choice) == 0 {
		return r.tree(l.low[posState][:], lzmaLenLowBits)
	}
	if r.bit(&l.choice2) == 0 {
		return 8 + r.tree(l.mid[posState][:], lzmaLenMidBits)
	}
	return 16 + r.tree(l.high[:], lzmaLenHighBit)
}

// lzmaDecode decodes a stream in the LZMA alone format.
func lzmaDecode(in []byte) ([]byte, error) {
	if len(in) < lzmaHeaderSize {
		return nil, fmt.Errorf("lzma: %d bytes are less than the header: %w", len(in), errLZMACorrupt)
	}

	props := uint32(in[0])
	if props >= 9*5*5 {
		return nil, fmt.Errorf("lzma: invalid properties %d: %w", props, errLZMACorrupt)
	}
	lc := props % 9
	lp := props / 9 % 5
	pb := props / 45
	size := binary.LittleEndian.Uint64(in[5:13])
	if size != lzmaUnknown && size > maxReplayData {
		return nil, fmt.Errorf("lzma: data of %d bytes is too large", size)
	}

	var rc rangeDecoder
	if err := rc.init(in[lzmaHeaderSize:]); err != nil {
		return nil, err
	}

	var (
		isMatch    [lzmaStates << lzmaPosBitsMax]uint16
		isRep      [lzmaStates]uint16
		isRepG0    [lzmaStates]uint16
		isRepG1    [lzmaStates]uint16
		isRepG2    [lzmaStates]uint16
		isRep0Long [lzmaStates << lzmaPosBitsMax]uint16
		posSlot    [lzmaLenToPos][1 << 6]uint16
		special    [1 + lzmaFullDist - lzmaEndPosSlot]uint16
		align      [1 << lzmaAlignBits]uint16
		lenDec     lzmaLenDecoder
		repLenDec  lzmaLenDecoder
	)
	fill(isMatch[:])
	fill(isRep[:])
	fill(isRepG0[:])
	fill(isRepG1[:])
	fill(isRepG2[:])
	fill(isRep0Long[:])
	for i := range posSlot {
		fill(posSlot[i][:])
	}
	fill(special[:])
	fill(align[:])
	lenDec.init()
	repLenDec.init()
	literal := make([]uint16, 0x300<<(lc+lp))
	fill(literal)

	capacity := 0
	if size != lzmaUnknown {
		capacity = int(size)
	}
	out := make([]byte, 0, capacity)

	var (
		state                  uint32
		rep0, rep1, rep2, rep3 uint32
		pbMask                 = uint32(1)<<pb - 1
		lpMask                 = uint32(1)<<lp - 1
	)

	for size == lzmaUnknown || uint64(len(out)) < size {
		if rc.err != nil {
			return nil, rc.err
		}
		if len(out) >= maxReplayData {
			return nil, fmt.Errorf("lzma: data is larger than %d bytes", maxReplayData)
		}

		pos := uint32(len(out))
		posState := pos & pbMask

		if rc.bit(&isMatch[state<<lzmaPosBitsMax+posState]) == 0 {
			var prev uint32
			if len(out) > 0 {
				prev = uint32(out[len(out)-1])
			}
			probs := literal[0x300*((pos&lpMask)<<lc+prev>>(8-lc)):]
			sym := uint32(1)
			if state >= 7 {
				if uint32(len(out)) <= rep0 {
					return nil, errLZMACorrupt
				}
				match := uint32(out[len(out)-int(rep0)-1])
				for sym < 0x100 {
					matchBit := match >> 7 & 1
					match <<= 1
					b := rc.bit(&probs[(1+matchBit)<<8+sym])
					sym = sym<<1 | b
					if matchBit != b {
						break
					}
				}
			}
			for sym < 0x100 {
				sym = sym<<1 | rc.bit(&probs[sym])
			}
			out = append(out, byte(sym))
			switch {
			case state < 4:
				state = 0
			case state < 10:
				state -= 3
			default:
				state -= 6
			}
			continue
		}

		var length uint32
		if rc.bit(&isRep[state]) == 0 {
			rep3, rep2, rep1 = rep2, rep1, rep0
			length = lenDec.decode(&rc, posState)
			if state < 7 {
				state = 7
			} else {
				state = 10
			}

			lenState := length
			if lenState > lzmaLenToPos-1 {
				lenState = lzmaLenToPos - 1
			}
			slot := rc.tree(posSlot[lenState][:], 6)
			if slot < 4 {
				rep0 = slot
			} else {
				bits := uint(slot>>1) - 1
				dist := (2 | slot&1) << bits
				if slot < lzmaEndPosSlot {
					// The tree of this slot is indexed from 1 at its start.
					dist += rc.reverseTree(special[dist-slot:], bits)
				} else {
					dist += rc.direct(bits-lzmaAlignBits) << lzmaAlignBits
					dist += rc.reverseTree(align[:], lzmaAlignBits)
				}
				rep0 = dist
				if rep0 == 0xFFFFFFFF {
					// The end marker.
					if rc.err != nil {
						return nil, rc.err
					}
					if size != lzmaUnknown && uint64(len(out)) != size {
						return nil, fmt.Errorf("lzma: the data ends at %d of %d bytes: %w", len(out), size, errLZMACorrupt)
					}
					return out, nil
				}
			}
		} else {
			if len(out) == 0 {
				return nil, errLZMACorrupt
			}
			if rc.bit(&isRepG0[state]) == 0 {
				if rc.bit(&isRep0Long[state<<lzmaPosBitsMax+posState]) == 0 {
					// A rep of length one.
					if uint32(len(out)) <= rep0 {
						return nil, errLZMACorrupt
					}
					out = append(out, out[len(out)-int(rep0)-1])
					if state < 7 {
						state = 9
					} else {
						state = 11
					}
					continue
				}
			} else {
				var dist uint32
				if rc.bit(&isRepG1[state]) == 0 {
					dist = rep1
				} else {
					if rc.bit(&isRepG2[state]) == 0 {
						dist = rep2
					} else {
						dist = rep3
						rep3 = rep2
					}
					rep2 = rep1
				}
				rep1 = rep0
				rep0 = dist
			}
			length = repLenDec.decode(&rc, posState)
			if state < 7 {
				state = 8
			} else {
				state = 11
			}
		}

		n := int(length) + lzmaMatchMin
		if uint32(len(out)) <= rep0 {
			return nil, fmt.Errorf("lzma: distance %d is before the start: %w", rep0, errLZMACorrupt)
		}
		if size != lzmaUnknown && uint64(len(out))+uint64(n) > size {
			return nil, fmt.Errorf("lzma: a match goes past the end of the data: %w", errLZMACorrupt)
		}
		if len(out)+n > maxReplayData {
			return nil, fmt.Errorf("lzma: data is larger than %d bytes", maxReplayData)
		}
		// The source may overlap the bytes being written, so one at a time.
		from := len(out) - int(rep0) - 1
		for i := 0; i < n; i++ {
			out = append(out, out[from+i])
		}
	}

	if rc.err != nil {
		return nil, rc.err
	}
	return out, nil
}
