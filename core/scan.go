package core

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"strconv"
)

// Scan is a quick look at a model file before it is opened: how big it is and roughly how many vertices and faces it
// holds, counted without building anything, so a very heavy file can be flagged before it slows Forge down.
type Scan struct {
	Bytes    int64
	Vertices int
	Faces    int // triangles (a face with more corners counts as the triangles it will become)
	Known    bool
}

// ScanModelFile reads path in blocks and counts what it finds. ext is ".obj", ".xml" or ".forge". It stops early once
// the counts are beyond any threshold (limit faces) and never holds more than one block in memory.
func ScanModelFile(path, ext string, limit int) Scan {
	f, err := os.Open(path)
	if err != nil {
		return Scan{}
	}
	defer f.Close()
	var s Scan
	if st, err := f.Stat(); err == nil {
		s.Bytes = st.Size()
	}
	if ext == ".forge" {
		return s // a project says its own counts once unpacked
	}
	switch ext {
	case ExtSTL, ExtPLY, ExtOFF, ExtGLB, ExtGLTF:
		scanMeshHeader(f, ext, &s)
		return s
	}
	s.Known = true
	buf := make([]byte, 1<<20)
	startOfLine := true
	var carry []byte // the end of the last block (a line may cross blocks)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			chunk := append(carry[:0:0], carry...)
			chunk = append(chunk, buf[:n]...)
			cut := bytes.LastIndexByte(chunk, '\n')
			if err == nil && cut >= 0 && cut < len(chunk)-1 {
				carry = append([]byte(nil), chunk[cut+1:]...)
				chunk = chunk[:cut+1]
			} else {
				carry = nil
			}
			switch ext {
			case ".obj":
				scanObj(chunk, &s, &startOfLine)
			default:
				scanXML(chunk, &s)
			}
			if limit > 0 && s.Faces > limit {
				return s
			}
		}
		if err == io.EOF || err != nil {
			break
		}
	}
	if len(carry) > 0 { // the last line had no newline after it
		if ext == ".obj" {
			scanObj(carry, &s, &startOfLine)
		} else {
			scanXML(carry, &s)
		}
	}
	return s
}

func scanObj(b []byte, s *Scan, sol *bool) {
	for len(b) > 0 {
		line := b
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			line, b = b[:i], b[i+1:]
		} else {
			b = nil
		}
		line = bytes.TrimLeft(line, " \t")
		if len(line) < 2 {
			continue
		}
		switch {
		case line[0] == 'v' && (line[1] == ' ' || line[1] == '\t'):
			s.Vertices++
		case line[0] == 'f' && (line[1] == ' ' || line[1] == '\t'):
			corners := len(bytes.Fields(line)) - 1
			if corners >= 3 {
				s.Faces += corners - 2
			}
		}
	}
}

func scanXML(b []byte, s *Scan) {
	s.Faces += bytes.Count(b, []byte(`Type="Triangle"`))
	s.Vertices += bytes.Count(b, []byte(`Type="MacroNode"`))
}

// scanMeshHeader takes the counts the newer formats state at their start (binary STL, PLY and OFF say how many
// vertices and faces follow; text STL is counted by its facets). glTF and GLB are judged by their size alone.
func scanMeshHeader(f *os.File, ext string, s *Scan) {
	head := make([]byte, 64<<10)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch ext {
	case ExtSTL:
		if n >= 84 {
			c := int64(binary.LittleEndian.Uint32(head[80:84]))
			if 84+50*c == s.Bytes || !looksLikeASCIISTL(head) {
				if room := (s.Bytes - 84) / 50; c > room { // a cut-off file holds fewer faces than it says
					c = room
				}
				s.Faces, s.Vertices, s.Known = int(c), int(c)*3, true
				return
			}
		}
		// text: count the facets block by block
		f.Seek(0, io.SeekStart)
		buf := make([]byte, 1<<20)
		tail := []byte{}
		for {
			k, err := f.Read(buf)
			if k > 0 {
				chunk := append(tail, buf[:k]...)
				s.Faces += bytes.Count(chunk, []byte("endfacet"))
				if len(chunk) > 7 {
					tail = append([]byte(nil), chunk[len(chunk)-7:]...)
				} else {
					tail = append([]byte(nil), chunk...)
				}
				// 7 bytes are kept: enough to finish a word cut by the block edge, too few to hold one whole
			}
			if err != nil {
				break
			}
		}
		s.Vertices, s.Known = s.Faces*3, true
	case ExtPLY:
		if !bytes.HasPrefix(head, []byte("ply")) {
			return
		}
		for _, ln := range bytes.Split(head, []byte("\n")) {
			w := bytes.Fields(ln)
			if len(w) >= 3 && string(w[0]) == "element" {
				v, err := strconv.Atoi(string(w[2]))
				if err != nil || v < 0 {
					continue
				}
				switch string(w[1]) {
				case "vertex":
					s.Vertices = v
				case "face":
					s.Faces = v
				}
			}
			if len(w) == 1 && string(w[0]) == "end_header" {
				break
			}
		}
		s.Known = true
	case ExtOFF:
		var nums []int
		for _, ln := range bytes.Split(head, []byte("\n")) {
			if c := bytes.IndexByte(ln, '#'); c >= 0 {
				ln = ln[:c]
			}
			for _, w := range bytes.Fields(ln) {
				if v, err := strconv.Atoi(string(w)); err == nil {
					nums = append(nums, v)
				}
			}
			if len(nums) >= 2 {
				break
			}
		}
		if len(nums) >= 2 && nums[0] >= 0 && nums[1] >= 0 {
			s.Vertices, s.Faces, s.Known = nums[0], nums[1], true
		}
	}
}
