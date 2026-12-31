package channelintegration

import "encoding/binary"

// mp4Info reads the duration (moov > mvhd) and frame size (trak > tkhd) of
// an MP4/MOV file from its header; ok is false when there is none.
func mp4Info(b []byte) (w, h int, seconds float64, ok bool) {
	var walk func(start, end int, fn func(typ string, body, end int))
	walk = func(start, end int, fn func(typ string, body, end int)) {
		for o := start; o+8 <= end; {
			size := int(binary.BigEndian.Uint32(b[o:]))
			header := 8
			switch size {
			case 1:
				if o+16 > end {
					return
				}
				size = int(binary.BigEndian.Uint64(b[o+8:]))
				header = 16
			case 0:
				size = end - o
			}
			if size < header || o+size > end || size < 0 {
				return
			}
			fn(string(b[o+4:o+8]), o+header, o+size)
			o += size
		}
	}
	walk(0, len(b), func(typ string, body, end int) {
		if typ != "moov" {
			return
		}
		walk(body, end, func(typ string, body, end int) {
			switch typ {
			case "mvhd":
				if body+32 > end {
					return
				}
				var scale uint32
				var dur uint64
				if b[body] == 1 {
					scale, dur = binary.BigEndian.Uint32(b[body+20:]), binary.BigEndian.Uint64(b[body+24:])
				} else {
					scale, dur = binary.BigEndian.Uint32(b[body+12:]), uint64(binary.BigEndian.Uint32(b[body+16:]))
				}
				if scale > 0 {
					seconds = float64(dur) / float64(scale)
				}
			case "trak":
				walk(body, end, func(typ string, body, end int) {
					if typ != "tkhd" || w > 0 {
						return
					}
					off := body + 76
					if b[body] == 1 {
						off = body + 88
					}
					if off+8 > end {
						return
					}
					tw, th := int(binary.BigEndian.Uint32(b[off:])>>16), int(binary.BigEndian.Uint32(b[off+4:])>>16)
					if tw > 0 && th > 0 {
						w, h = tw, th
					}
				})
			}
		})
	})
	return w, h, seconds, seconds > 0 && w > 0
}
