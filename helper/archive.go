package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"
)

const angle = "-2.792526803190927"

type fragment struct {
	offset, size, packed uint64
	compression          byte
}

type resource struct {
	name      string
	fragments []fragment
}

// Read only the index and the VTF fragments. Other resources stay with the
// original provider and are never copied into this addon's output.
func readVTF(path string) (string, []byte, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil, nil, err
	}
	defer f.Close()
	header := make([]byte, 48)
	if _, err = io.ReadFull(f, header); err != nil {
		return "", nil, nil, err
	}
	version := binary.LittleEndian.Uint32(header[4:])
	if string(header[:4]) != "ERPK" || version < 3 || version > 4 {
		return "", nil, nil, fmt.Errorf("unsupported ERP header")
	}
	dataOffset := binary.LittleEndian.Uint64(header[32:])
	if dataOffset < 56 || dataOffset > 32<<20 {
		return "", nil, nil, fmt.Errorf("invalid ERP index size")
	}
	index := make([]byte, int(dataOffset)-48)
	if _, err = io.ReadFull(f, index); err != nil {
		return "", nil, nil, err
	}
	r := bytes.NewReader(index)
	var count, total uint32
	if err = binary.Read(r, binary.LittleEndian, &count); err != nil {
		return "", nil, nil, err
	}
	if err = binary.Read(r, binary.LittleEndian, &total); err != nil {
		return "", nil, nil, err
	}
	var found []resource
	for i := uint32(0); i < count; i++ {
		var length uint32
		if err = binary.Read(r, binary.LittleEndian, &length); err != nil {
			return "", nil, nil, err
		}
		if length > uint32(r.Len()) {
			return "", nil, nil, io.ErrUnexpectedEOF
		}
		entry := make([]byte, length)
		if _, err = io.ReadFull(r, entry); err != nil {
			return "", nil, nil, err
		}
		e := bytes.NewReader(entry)
		var nameLen uint16
		if err = binary.Read(e, binary.LittleEndian, &nameLen); err != nil {
			return "", nil, nil, err
		}
		name := make([]byte, nameLen)
		if _, err = io.ReadFull(e, name); err != nil {
			return "", nil, nil, err
		}
		skip := 20
		if version >= 4 {
			skip += 2
		}
		if e.Len() < skip+1 {
			return "", nil, nil, io.ErrUnexpectedEOF
		}
		e.Seek(int64(skip), io.SeekCurrent)
		n, _ := e.ReadByte()
		res := resource{name: strings.TrimRight(string(name), "\x00")}
		for j := byte(0); j < n; j++ {
			fr := make([]byte, 33)
			if _, err = io.ReadFull(e, fr); err != nil {
				return "", nil, nil, err
			}
			res.fragments = append(res.fragments, fragment{
				offset:      binary.LittleEndian.Uint64(fr[4:]),
				size:        binary.LittleEndian.Uint64(fr[12:]),
				compression: fr[24],
				packed:      binary.LittleEndian.Uint64(fr[25:]),
			})
		}
		if strings.HasSuffix(res.name, ".vtf") {
			found = append(found, res)
		}
	}
	if len(found) != 1 || len(found[0].fragments) != 2 {
		return "", nil, nil, fmt.Errorf("expected one two-fragment VTF, got %d", len(found))
	}
	decode := func(fr fragment) ([]byte, error) {
		if fr.size > 8<<20 || fr.packed > 8<<20 {
			return nil, fmt.Errorf("VTF exceeds size limit")
		}
		data := make([]byte, fr.packed)
		if _, err := f.ReadAt(data, int64(dataOffset+fr.offset)); err != nil {
			return nil, err
		}
		switch fr.compression {
		case 0x11:
			dec, err := zstd.NewReader(nil, zstd.WithDecoderMaxMemory(16<<20))
			if err != nil {
				return nil, err
			}
			defer dec.Close()
			data, err = dec.DecodeAll(data, nil)
			if err != nil {
				return nil, err
			}
		case 0x91:
		default:
			return nil, fmt.Errorf("unsupported VTF compression %x", fr.compression)
		}
		if uint64(len(data)) != fr.size {
			return nil, fmt.Errorf("VTF size mismatch")
		}
		return data, nil
	}
	data, err := decode(found[0].fragments[0])
	if err != nil {
		return "", nil, nil, err
	}
	stats, err := decode(found[0].fragments[1])
	return found[0].name, data, stats, err
}

// BXML records carry their own length. Preserve all bytes except the value of
// F1Aero/DRSRotationAngleRadians and that record's length, then rebuild TSMD.
func patchVTF(data, oldStats []byte) ([]byte, []byte, error) {
	if !bytes.HasPrefix(data, []byte("\x01BXML")) || len(oldStats) != 120 ||
		string(oldStats[:4]) != "TSMD" || binary.LittleEndian.Uint32(oldStats[4:]) != 1 {
		return nil, nil, fmt.Errorf("unsupported VTF or TSMD")
	}
	out := append([]byte(nil), data[:5]...)
	categories := make([][]string, 7)
	stack := []string{}
	changed := 0
	for pos := 5; pos < len(data); {
		if len(data)-pos < 6 {
			return nil, nil, io.ErrUnexpectedEOF
		}
		end := pos + 2 + int(binary.LittleEndian.Uint16(data[pos:]))
		if end < pos+6 || end > len(data) {
			return nil, nil, fmt.Errorf("invalid BXML record")
		}
		kind := data[pos+2]
		attrs := int(binary.LittleEndian.Uint16(data[pos+4:]))
		body := data[pos+6 : end]
		rec := append([]byte(nil), data[pos:end]...)
		readString := func(at *int) (string, error) {
			if *at > len(body) {
				return "", io.ErrUnexpectedEOF
			}
			n := bytes.IndexByte(body[*at:], 0)
			if n < 0 {
				return "", io.ErrUnexpectedEOF
			}
			s := string(body[*at : *at+n])
			*at += n + 1
			return s, nil
		}
		at := 0
		switch kind {
		case 0:
			name, err := readString(&at)
			if err != nil {
				return nil, nil, err
			}
			categories[2] = append(categories[2], name)
			for i := 0; i < attrs; i++ {
				key, err := readString(&at)
				if err != nil {
					return nil, nil, err
				}
				start := at
				value, err := readString(&at)
				if err != nil {
					return nil, nil, err
				}
				if name == "DRSRotationAngleRadians" && len(stack) > 0 &&
					stack[len(stack)-1] == "F1Aero" && key == "value" {
					changed++
					rec = append(append(append([]byte{}, data[pos:pos+6+start]...), []byte(angle)...), data[pos+6+at-1:end]...)
					binary.LittleEndian.PutUint16(rec, uint16(len(rec)-2))
					value = angle
				}
				categories[0] = append(categories[0], key)
				categories[1] = append(categories[1], value)
			}
			if at != len(body) {
				return nil, nil, fmt.Errorf("invalid BXML attributes")
			}
			stack = append(stack, name)
		case 1:
			text, err := readString(&at)
			if err != nil || attrs != 0 || at != len(body) {
				return nil, nil, fmt.Errorf("invalid BXML text")
			}
			categories[3] = append(categories[3], text)
		case 5:
			if len(stack) == 0 || len(body) != 0 || attrs != 0 {
				return nil, nil, fmt.Errorf("invalid BXML closing record")
			}
			stack = stack[:len(stack)-1]
		case 6:
			if len(stack) != 0 || len(body) != 0 || attrs != 0 {
				return nil, nil, fmt.Errorf("invalid BXML tail")
			}
		default:
			return nil, nil, fmt.Errorf("unsupported BXML record %d", kind)
		}
		out = append(out, rec...)
		pos = end
	}
	if changed != 1 || len(stack) != 0 {
		return nil, nil, fmt.Errorf("expected one F1Aero wing angle, got %d", changed)
	}
	categories[4] = append(append([]string{}, categories[2]...), categories[0]...)
	categories[5] = append(append([]string{}, categories[1]...), categories[3]...)
	categories[6] = append(append([]string{}, categories[4]...), categories[5]...)
	stats := append([]byte(nil), oldStats[:8]...)
	for _, unique := range []bool{false, true} {
		for _, strings := range categories {
			var count, size uint32
			seen := map[string]bool{}
			for _, s := range strings {
				if unique && seen[s] {
					continue
				}
				seen[s] = true
				count++
				size += uint32(len(s))
			}
			stats = binary.LittleEndian.AppendUint32(stats, count)
			stats = binary.LittleEndian.AppendUint32(stats, size)
		}
	}
	return out, stats, nil
}
