package core

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"strings"
)

// The .forge project file keeps a whole project in one file: the mesh, its faces, materials and pictures, the UV
// layout, the snapshots and the animation, the parts, the reference pictures with where each one sits, and the names
// used for export. Nothing in it is code: it is a list of named blocks of data.
//
//	"FORGEPRJ"            8 bytes
//	format version        4 bytes, big endian (this is 1)
//	size of the payload   8 bytes, before compression
//	CRC-32 of the payload 4 bytes
//	the payload, compressed with deflate:
//	    repeated: name length (2 bytes), name, data length (4 bytes), data
//
// A file with a different magic, a newer format, a wrong size or a wrong checksum is refused with a plain message
// before anything is changed.

const (
	ProjectExt     = ".forge"
	projectMagic   = "FORGEPRJ"
	ProjectVersion = 1
	// ProjectMaxBytes is the most a project may hold once unpacked; a file that claims more is not read.
	ProjectMaxBytes = 1 << 30
)

// Errors a project file can fail with. The messages are meant to be shown to the user.
var (
	ErrNotProject  = errors.New("this is not a Forge project file")
	ErrNewerFormat = errors.New("this project was saved by a newer Forge")
	ErrDamaged     = errors.New("this project file is damaged or incomplete")
	ErrTooBig      = errors.New("this project is too large to open safely")
)

// ProjectFileOK says whether name is one of the blocks a project may hold. Anything else is ignored when reading, so a
// project can never write outside Forge's own folder.
func ProjectFileOK(name string) bool {
	switch name {
	case "state.bin", "uvs.bin", "textures.bin", "snapshots.bin", "anim.bin", "links.json", "guides.json", "kind.txt", "parts.txt", "references.txt", "project.txt":
		return true
	}
	if strings.HasPrefix(name, "reference-") && strings.HasSuffix(name, ".png") {
		switch name[len("reference-") : len(name)-len(".png")] {
		case "top", "front", "side":
			return true
		}
	}
	return false
}

// PackProject builds the bytes of a project file from its blocks (in the order given).
func PackProject(names []string, files map[string][]byte) ([]byte, error) {
	var payload bytes.Buffer
	for _, n := range names {
		d := files[n]
		if !ProjectFileOK(n) {
			continue
		}
		var h [2]byte
		binary.BigEndian.PutUint16(h[:], uint16(len(n)))
		payload.Write(h[:])
		payload.WriteString(n)
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(len(d)))
		payload.Write(l[:])
		payload.Write(d)
		if payload.Len() > ProjectMaxBytes {
			return nil, ErrTooBig
		}
	}
	var z bytes.Buffer
	fw, err := flate.NewWriter(&z, flate.DefaultCompression)
	if err != nil {
		return nil, err
	}
	fw.Write(payload.Bytes())
	if err := fw.Close(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString(projectMagic)
	var v [4]byte
	binary.BigEndian.PutUint32(v[:], ProjectVersion)
	out.Write(v[:])
	var sz [8]byte
	binary.BigEndian.PutUint64(sz[:], uint64(payload.Len()))
	out.Write(sz[:])
	var c [4]byte
	binary.BigEndian.PutUint32(c[:], crc32.ChecksumIEEE(payload.Bytes()))
	out.Write(c[:])
	out.Write(z.Bytes())
	return out.Bytes(), nil
}

// UnpackProject reads the bytes of a project file and returns its blocks. It never panics on a bad file.
func UnpackProject(data []byte) (files map[string][]byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			files, err = nil, ErrDamaged
		}
	}()
	const head = 8 + 4 + 8 + 4
	if len(data) < 8 || string(data[:8]) != projectMagic {
		return nil, ErrNotProject
	}
	if len(data) < head {
		return nil, ErrDamaged
	}
	if binary.BigEndian.Uint32(data[8:12]) > ProjectVersion {
		return nil, ErrNewerFormat
	}
	size := binary.BigEndian.Uint64(data[12:20])
	if size > ProjectMaxBytes {
		return nil, ErrTooBig
	}
	want := binary.BigEndian.Uint32(data[20:24])
	fr := flate.NewReader(bytes.NewReader(data[head:]))
	payload, rerr := io.ReadAll(io.LimitReader(fr, int64(size)+1))
	if rerr != nil || uint64(len(payload)) != size || crc32.ChecksumIEEE(payload) != want {
		return nil, ErrDamaged
	}
	files = map[string][]byte{}
	for p := 0; p < len(payload); {
		if p+2 > len(payload) {
			return nil, ErrDamaged
		}
		nl := int(binary.BigEndian.Uint16(payload[p:]))
		p += 2
		if nl == 0 || p+nl+4 > len(payload) {
			return nil, ErrDamaged
		}
		name := string(payload[p : p+nl])
		p += nl
		dl := int(binary.BigEndian.Uint32(payload[p:]))
		p += 4
		if dl < 0 || p+dl > len(payload) {
			return nil, ErrDamaged
		}
		if ProjectFileOK(name) {
			files[name] = payload[p : p+dl : p+dl]
		}
		p += dl
	}
	if len(files["state.bin"]) == 0 {
		return nil, ErrDamaged
	}
	return files, nil
}

// ProjectGeometry decodes only the mesh of a project's state block into m and says whether it was usable.
func ProjectGeometry(files map[string][]byte, m *Model) bool {
	return decodeState(files["state.bin"], m) == nil
}

// VerifyProjectFile reads a project file back from the disk and checks it the way opening it would: the container, the
// checksum and a mesh that decodes. Saving uses it so a project that did not reach the disk intact is reported at once
// instead of being found damaged months later.
func VerifyProjectFile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	files, err := UnpackProject(b)
	if err != nil {
		return err
	}
	if !ProjectGeometry(files, NewModel()) {
		return ErrDamaged
	}
	return nil
}
