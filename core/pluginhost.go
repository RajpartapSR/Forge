package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Program plugins. Forge starts the plugin's program for one call at a time (a command, an import or an export),
// writes one JSON request to its standard input and reads one JSON reply from its standard output. The program never
// gets a way to reach into Forge: a command can only answer with a list of edits, and Forge checks every one of them
// before it changes anything, so a bad or hostile reply changes nothing. (Forge cannot limit what the program itself
// does on the computer, which is why the user approves each program first; see the app.)

const (
	PluginProtocol     = 1
	maxPluginOps       = 200000
	maxPluginVerts     = 2000000
	maxPluginFaces     = 4000000
	maxPluginRequestMB = 256
)

// maxPluginReply is the most a program may answer with (a variable so tests can lower it).
var maxPluginReply = 64 << 20

// PluginModel is the part of the model a program is sent: vertices and faces with their ids.
type PluginModel struct {
	Vertices []PluginVertex `json:"vertices"`
	Faces    []PluginFace   `json:"faces"`
}

type PluginVertex struct {
	ID int     `json:"id"`
	X  float32 `json:"x"`
	Y  float32 `json:"y"`
	Z  float32 `json:"z"`
}

type PluginFace struct {
	ID int    `json:"id"`
	V  [3]int `json:"v"`
}

// PluginRequest is what a program is sent.
type PluginRequest struct {
	V       int          `json:"v"`
	Op      string       `json:"op"`                // "command", "import" or "export"
	Command string       `json:"command,omitempty"` // the command id
	Format  string       `json:"format,omitempty"`  // the format id (import and export)
	Path    string       `json:"path,omitempty"`    // the file to read or write (import and export)
	Scope   string       `json:"scope,omitempty"`   // "selection" or "model": what Model holds (commands)
	Model   *PluginModel `json:"model,omitempty"`
}

// PluginOp is one edit a command asks for.
type PluginOp struct {
	Op       string            `json:"op"` // add_vertex, move_vertex, remove_vertex, add_face, remove_face, select
	ID       *int              `json:"id,omitempty"`
	Ref      string            `json:"ref,omitempty"` // add_vertex: a name later ops can use for the new vertex
	X        *float64          `json:"x,omitempty"`
	Y        *float64          `json:"y,omitempty"`
	Z        *float64          `json:"z,omitempty"`
	V        []json.RawMessage `json:"v,omitempty"`        // add_face: three or four vertices, as ids or refs
	Vertices []json.RawMessage `json:"vertices,omitempty"` // select: vertices, as ids or refs
}

// PluginMesh is a mesh an import answers with. Faces hold 3 or 4 zero-based vertex numbers.
type PluginMesh struct {
	Vertices [][3]float64 `json:"vertices"`
	Faces    [][]int      `json:"faces"`
}

// PluginReply is what a program answers with.
type PluginReply struct {
	OK      bool        `json:"ok"`
	Error   string      `json:"error,omitempty"`
	Message string      `json:"message,omitempty"`
	Ops     []PluginOp  `json:"ops,omitempty"`
	Mesh    *PluginMesh `json:"mesh,omitempty"`
}

// PluginSaid is an error the program reported itself (ok is false), such as "nothing is selected". It is not a fault of
// the program: it is the program telling the user something.
type PluginSaid struct{ Msg string }

func (e *PluginSaid) Error() string { return e.Msg }

// ErrPluginChanged says the plugin's files are not the ones the user approved.
var ErrPluginChanged = errors.New("the plugin was changed after it was approved")

// BuildPluginModel makes the model a command is sent. With ids it holds those vertices and the faces whose three
// corners are all among them; with nil it holds everything. It also returns the sets of ids that were sent, which
// is all the reply may touch.
func (m *Model) BuildPluginModel(ids []int) (pm *PluginModel, nodes, tris map[int]bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var want map[int]bool
	if ids != nil {
		want = make(map[int]bool, len(ids))
		for _, id := range ids {
			if m.Nodes[id] != nil {
				want[id] = true
			}
		}
	}
	pm = &PluginModel{Vertices: []PluginVertex{}, Faces: []PluginFace{}}
	nodes, tris = map[int]bool{}, map[int]bool{}
	for _, id := range m.orderedNodeIDsLocked() {
		if want != nil && !want[id] {
			continue
		}
		n := m.Nodes[id]
		pm.Vertices = append(pm.Vertices, PluginVertex{id, n.X, n.Y, n.Z})
		nodes[id] = true
	}
	for _, id := range m.orderedTriIDsLocked() {
		t := m.Triangles[id]
		if want != nil && !(want[t.IDs[0]] && want[t.IDs[1]] && want[t.IDs[2]]) {
			continue
		}
		pm.Faces = append(pm.Faces, PluginFace{id, t.IDs})
		tris[id] = true
	}
	return
}

func (m *Model) orderedNodeIDsLocked() []int {
	ids := make([]int, 0, len(m.Nodes))
	for id := range m.Nodes {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func (m *Model) orderedTriIDsLocked() []int {
	ids := make([]int, 0, len(m.Triangles))
	for id := range m.Triangles {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

// pluginCoord checks a coordinate a program sent.
func pluginCoord(p *float64) (float32, bool) {
	if p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) || math.Abs(*p) > 1e6 {
		return 0, false
	}
	return float32(*p), true
}

// ref is a vertex named in an op: an id of the model or the ref of a vertex the same reply adds.
type pluginVertexRef struct {
	id  int
	ref string
}

func parsePluginRef(raw json.RawMessage) (pluginVertexRef, bool) {
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		i, err := n.Int64()
		if err != nil || i < 0 || i > 1<<31-1 {
			return pluginVertexRef{}, false
		}
		return pluginVertexRef{id: int(i)}, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && s != "" && len(s) <= 40 {
		return pluginVertexRef{id: -1, ref: s}, true
	}
	return pluginVertexRef{}, false
}

// PluginEdit is what ApplyPluginOps did.
type PluginEdit struct {
	Made     Made  // vertices and faces that were added
	Selected []int // vertices the reply asked to select
	Moved    int
	Removed  int
}

// ApplyPluginOps checks every op against the model, then applies all of them as one undo step. If any op is wrong,
// nothing is changed and the error says which one. Ops may only name vertices and faces in the sent sets.
func (m *Model) ApplyPluginOps(ops []PluginOp, sentNodes, sentTris map[int]bool) (PluginEdit, error) {
	var res PluginEdit
	if len(ops) > maxPluginOps {
		return res, errors.New("the plugin asked for too many changes")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	type addV struct {
		ref     string
		x, y, z float32
	}
	type moveV struct {
		id      int
		x, y, z float32
	}
	type addF struct{ v []pluginVertexRef }
	var adds []addV
	var moves []moveV
	var addFaces []addF
	var selects [][]pluginVertexRef
	removeV, removeF := map[int]bool{}, map[int]bool{}
	refs := map[string]int{} // ref -> index in adds
	bad := func(i int, why string) error { return fmt.Errorf("change %d: %s", i+1, why) }
	known := func(r pluginVertexRef) bool {
		if r.id >= 0 {
			return sentNodes[r.id] && m.Nodes[r.id] != nil && !removeV[r.id]
		}
		_, ok := refs[r.ref]
		return ok
	}

	// pass 1: the removals first (they decide which ids may still be named), then everything else in order
	for i, op := range ops {
		switch op.Op {
		case "remove_vertex":
			if op.ID == nil || !sentNodes[*op.ID] || m.Nodes[*op.ID] == nil {
				return res, bad(i, "remove_vertex names a vertex that was not sent")
			}
			removeV[*op.ID] = true
		case "remove_face":
			if op.ID == nil || !sentTris[*op.ID] || m.Triangles[*op.ID] == nil {
				return res, bad(i, "remove_face names a face that was not sent")
			}
			removeF[*op.ID] = true
		}
	}
	for i, op := range ops {
		switch op.Op {
		case "add_vertex":
			x, ok1 := pluginCoord(op.X)
			y, ok2 := pluginCoord(op.Y)
			z, ok3 := pluginCoord(op.Z)
			if !ok1 || !ok2 || !ok3 {
				return res, bad(i, "add_vertex needs x, y and z numbers within 1,000,000")
			}
			if len(op.Ref) > 40 {
				return res, bad(i, "a ref is longer than 40 characters")
			}
			if op.Ref != "" {
				if _, dup := refs[op.Ref]; dup {
					return res, bad(i, "the ref "+op.Ref+" is used twice")
				}
				refs[op.Ref] = len(adds)
			}
			adds = append(adds, addV{op.Ref, x, y, z})
		case "move_vertex":
			x, ok1 := pluginCoord(op.X)
			y, ok2 := pluginCoord(op.Y)
			z, ok3 := pluginCoord(op.Z)
			if op.ID == nil || !sentNodes[*op.ID] || m.Nodes[*op.ID] == nil || removeV[*op.ID] {
				return res, bad(i, "move_vertex names a vertex that was not sent")
			}
			if !ok1 || !ok2 || !ok3 {
				return res, bad(i, "move_vertex needs x, y and z numbers within 1,000,000")
			}
			moves = append(moves, moveV{*op.ID, x, y, z})
		case "add_face":
			if len(op.V) != 3 && len(op.V) != 4 {
				return res, bad(i, "add_face needs three or four vertices")
			}
			var f addF
			seen := map[pluginVertexRef]bool{}
			for _, raw := range op.V {
				r, ok := parsePluginRef(raw)
				if !ok || !known(r) {
					return res, bad(i, "add_face names a vertex that does not exist")
				}
				if seen[r] {
					return res, bad(i, "add_face uses a vertex twice")
				}
				seen[r] = true
				f.v = append(f.v, r)
			}
			addFaces = append(addFaces, f)
		case "select":
			var list []pluginVertexRef
			for _, raw := range op.Vertices {
				r, ok := parsePluginRef(raw)
				if !ok || !known(r) {
					return res, bad(i, "select names a vertex that does not exist")
				}
				list = append(list, r)
			}
			selects = append(selects, list)
		case "remove_vertex", "remove_face":
		default:
			return res, bad(i, "unknown change "+strconv_q(op.Op))
		}
	}
	if len(adds) == 0 && len(moves) == 0 && len(addFaces) == 0 && len(removeV) == 0 && len(removeF) == 0 && len(selects) == 0 {
		return res, nil
	}
	if len(m.Nodes)+len(adds) > maxPluginVerts || len(m.Triangles)+2*len(addFaces) > maxPluginFaces {
		return res, errors.New("the model would become too large")
	}

	// everything is valid: apply
	if len(adds)+len(moves)+len(addFaces)+len(removeV)+len(removeF) > 0 {
		m.pushLocked()
	}
	for _, mv := range moves {
		n := m.Nodes[mv.id]
		n.X, n.Y, n.Z = mv.x, mv.y, mv.z
		res.Moved++
	}
	newIDs := make([]int, len(adds))
	for i, a := range adds {
		newIDs[i] = m.addNodeLocked(a.x, a.y, a.z, "def")
		res.Made.Nodes = append(res.Made.Nodes, newIDs[i])
	}
	resolve := func(r pluginVertexRef) int {
		if r.id >= 0 {
			return r.id
		}
		return newIDs[refs[r.ref]]
	}
	for _, f := range addFaces {
		ids := make([]int, len(f.v))
		for i, r := range f.v {
			ids[i] = resolve(r)
		}
		res.Made.Tris = append(res.Made.Tris, m.addTriLocked(ids[0], ids[1], ids[2]))
		if len(ids) == 4 {
			res.Made.Tris = append(res.Made.Tris, m.addTriLocked(ids[0], ids[2], ids[3]))
		}
	}
	for id := range removeF {
		delete(m.Triangles, id)
		res.Removed++
	}
	if len(removeV) > 0 {
		for id := range removeV {
			delete(m.Nodes, id)
			res.Removed++
		}
		for k, t := range m.Triangles {
			if removeV[t.IDs[0]] || removeV[t.IDs[1]] || removeV[t.IDs[2]] {
				delete(m.Triangles, k)
			}
		}
	}
	m.rev++
	for _, list := range selects {
		for _, r := range list {
			res.Selected = append(res.Selected, resolve(r))
		}
	}
	return res, nil
}

func strconv_q(s string) string {
	if len(s) > 30 {
		s = s[:30]
	}
	return fmt.Sprintf("%q", s)
}

// ImportPluginMesh adds the mesh a plugin import answered with, as one undo step. It checks the mesh first and adds
// nothing if it is wrong. Quads become two triangles.
func (m *Model) ImportPluginMesh(pm *PluginMesh) (Result, error) {
	if pm == nil || len(pm.Vertices) == 0 {
		return Result{}, errors.New("the plugin sent no mesh")
	}
	if len(pm.Vertices) > maxPluginVerts || len(pm.Faces) > maxPluginFaces {
		return Result{}, errors.New("the mesh is too large")
	}
	in := &meshIn{}
	for i, v := range pm.Vertices {
		for _, c := range v {
			if math.IsNaN(c) || math.IsInf(c, 0) || math.Abs(c) > 1e6 {
				return Result{}, fmt.Errorf("vertex %d has a coordinate that is not a number within 1,000,000", i)
			}
		}
		in.verts = append(in.verts, float32(v[0]), float32(v[1]), float32(v[2]))
	}
	n := len(pm.Vertices)
	for i, f := range pm.Faces {
		if len(f) != 3 && len(f) != 4 {
			return Result{}, fmt.Errorf("face %d does not have three or four corners", i)
		}
		for _, k := range f {
			if k < 0 || k >= n {
				return Result{}, fmt.Errorf("face %d names a vertex that does not exist", i)
			}
		}
		in.push([3]int32{int32(f[0]), int32(f[1]), int32(f[2])}, nil, -1)
		if len(f) == 4 {
			in.push([3]int32{int32(f[0]), int32(f[2]), int32(f[3])}, nil, -1)
		}
	}
	if len(in.tris) == 0 {
		return Result{}, errors.New("the plugin sent no faces")
	}
	return m.addMeshIn(in), nil
}

// ---------------------------------------------------------------- running the program

// RunPlugin starts the program of p for one call. approved is the hash the user approved: if the plugin's files no
// longer match it, nothing is started. The program has p.Timeout seconds. The returned reply has been read and
// shape-checked, but its ops and mesh are not applied (see ApplyPluginOps and ImportPluginMesh).
func RunPlugin(p *Plugin, approved string, req PluginRequest) (*PluginReply, error) {
	if p == nil || p.Kind != PluginProgram {
		return nil, errors.New("not a program plugin")
	}
	h, err := PluginHash(p.Dir, p.Run)
	if err != nil {
		return nil, errors.New("the plugin's files could not be read")
	}
	if approved == "" || h != approved {
		return nil, ErrPluginChanged
	}
	req.V = PluginProtocol
	body, err := json.Marshal(req)
	if err != nil {
		return nil, errors.New("the request could not be made")
	}
	if len(body) > maxPluginRequestMB<<20 {
		return nil, errors.New("the model is too large to send to a plugin")
	}
	body = append(body, '\n')

	to := time.Duration(p.Timeout) * time.Second
	if to <= 0 || to > maxTimeout*time.Second {
		to = defaultTimeout * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), to)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(p.Dir, p.Run))
	cmd.Dir = p.Dir
	cmd.Env = append(os.Environ(), "FORGE_PLUGIN=1", "FORGE_PLUGIN_ID="+p.ID, "FORGE_PROTOCOL=1")
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = bytes.NewReader(body)
	var out limitBuf
	out.max = maxPluginReply
	var errb limitBuf
	errb.max = 4096
	cmd.Stdout, cmd.Stderr = &out, &errb
	hidePluginWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, errors.New("the program could not be started")
	}
	werr := cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("the program took longer than %d seconds", p.Timeout)
	}
	if out.over {
		return nil, errors.New("the program answered with too much data")
	}
	if werr != nil && out.Len() == 0 {
		msg := "the program stopped with an error"
		if t := tidyPluginText(errb.String(), 160); t != "" {
			msg += ": " + t
		}
		return nil, errors.New(msg)
	}
	return ParsePluginReply(out.Bytes())
}

// ParsePluginReply reads a program's reply. It must be one JSON object; anything else is an error.
func ParsePluginReply(data []byte) (*PluginReply, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, errors.New("the program did not answer")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var r PluginReply
	if err := dec.Decode(&r); err != nil {
		return nil, errors.New("the program's answer could not be read")
	}
	if dec.More() {
		var junk json.RawMessage
		if dec.Decode(&junk) == nil || len(bytes.TrimSpace(data[dec.InputOffset():])) > 0 {
			return nil, errors.New("the program's answer could not be read")
		}
	}
	if !r.OK {
		msg := tidyPluginText(r.Error, 200)
		if msg == "" {
			msg = "the program reported an error"
		}
		return nil, &PluginSaid{msg}
	}
	r.Message = tidyPluginText(r.Message, 200)
	return &r, nil
}

// tidyPluginText makes text from a program safe to show: printable characters only, on one line, shortened.
func tidyPluginText(s string, max int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			r = ' '
		}
		if r < 32 || r == 127 || r == 0xFFFD {
			continue
		}
		b.WriteRune(r)
		if n++; n >= max {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// limitBuf keeps up to max bytes and notes when more arrived (the rest is dropped). It does not embed bytes.Buffer:
// the promoted ReadFrom would let io.Copy skip the limit.
type limitBuf struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (l *limitBuf) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); len(p) > room {
		l.over = true
		if room > 0 {
			l.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return l.buf.Write(p)
}

func (l *limitBuf) Len() int       { return l.buf.Len() }
func (l *limitBuf) Bytes() []byte  { return l.buf.Bytes() }
func (l *limitBuf) String() string { return l.buf.String() }

var _ io.Writer = (*limitBuf)(nil)
