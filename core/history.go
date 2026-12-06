package core

import "time"

// Undo and redo. The model keeps copies of its earlier states (the mesh is small, so a whole copy is
// cheap and always correct). Whatever changes the mesh calls Checkpoint first; the public editing
// methods below do that themselves.

const historyLimit = 100

// historyElementBudget caps how much mesh the undo steps hold on to, counted in vertices plus faces over all steps (a
// step costs about 100 bytes per element, so this is about 250 MB). Models of up to a few thousand faces keep all
// historyLimit steps; a model with 100,000 faces keeps the newest dozen or so instead of a hundred full copies, which
// would take well over a gigabyte. The newest step is always kept.
const historyElementBudget = 2500000

// historyPictureBudget caps the picture data that the undo steps hold on to. Every painted stroke makes a new
// picture, so a long painting session would otherwise keep a hundred copies of a large picture.
const historyPictureBudget = 256 << 20

type memo struct {
	nodes             map[int]DataNode
	tris              map[int]Triangle
	nextNode, nextTri int
	mats              []*Material
}

type history struct {
	undo, redo []*memo
	lastKey    string
	lastAt     time.Time
}

func (m *Model) memoLocked() *memo {
	s := &memo{nodes: make(map[int]DataNode, len(m.Nodes)), tris: make(map[int]Triangle, len(m.Triangles)), nextNode: m.NextNode, nextTri: m.NextTri, mats: append([]*Material(nil), m.Mats...)}
	for k, n := range m.Nodes {
		s.nodes[k] = *n
	}
	for k, t := range m.Triangles {
		s.tris[k] = *t
	}
	return s
}

func (m *Model) restoreLocked(s *memo) {
	m.Nodes = make(map[int]*DataNode, len(s.nodes))
	m.Triangles = make(map[int]*Triangle, len(s.tris))
	for k, n := range s.nodes {
		n := n
		m.Nodes[k] = &n
	}
	for k, t := range s.tris {
		t := t
		m.Triangles[k] = &t
	}
	m.NextNode, m.NextTri = s.nextNode, s.nextTri
	m.Mats = append([]*Material(nil), s.mats...)
	m.rev++
}

// pushLocked remembers the current state so the next change can be undone.
func (m *Model) pushLocked() {
	h := &m.hist
	h.undo = append(h.undo, m.memoLocked())
	if len(h.undo) > historyLimit {
		h.undo = append(h.undo[:0], h.undo[len(h.undo)-historyLimit:]...)
	}
	h.redo = nil
	h.lastKey = ""
	m.trimMeshLocked()
	m.trimPicturesLocked()
}

// trimMeshLocked forgets the oldest undo steps while the mesh copies they hold are over historyElementBudget.
func (m *Model) trimMeshLocked() {
	h := &m.hist
	total, keep := 0, 0
	for i := len(h.undo) - 1; i >= 0; i-- {
		total += len(h.undo[i].nodes) + len(h.undo[i].tris)
		if total > historyElementBudget && i < len(h.undo)-1 {
			break // this step would pass the budget: it and everything older go
		}
		keep = i
	}
	if keep > 0 {
		h.undo = append(h.undo[:0], h.undo[keep:]...)
	}
}

// trimPicturesLocked forgets the oldest undo steps while the pictures they alone hold on to are too big.
func (m *Model) trimPicturesLocked() {
	h := &m.hist
	if len(h.undo) < 2 {
		return
	}
	// how many steps use each picture (the newest steps are kept longest)
	total := 0
	seen := map[*Material]bool{}
	for _, mt := range m.Mats {
		if mt != nil && !seen[mt] {
			seen[mt] = true
			total += len(mt.PNG)
		}
	}
	keep := len(h.undo)
	for i := len(h.undo) - 1; i >= 0; i-- {
		for _, mt := range h.undo[i].mats {
			if mt != nil && !seen[mt] {
				seen[mt] = true
				total += len(mt.PNG)
			}
		}
		if total > historyPictureBudget && keep == len(h.undo) {
			keep = i + 1 // this step is already over budget: it and everything older go
			break
		}
	}
	if keep < len(h.undo) {
		h.undo = append(h.undo[:0], h.undo[keep:]...)
	}
}

// Checkpoint remembers the current mesh before the caller changes it directly (a drag, a typed value).
func (m *Model) Checkpoint() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushLocked()
}

// CheckpointKey is Checkpoint for a stream of small edits of the same kind (arrow-key nudges, typing
// into a field): edits with the same key less than a second apart count as one step.
func (m *Model) CheckpointKey(key string, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := &m.hist
	if h.lastKey == key && now.Sub(h.lastAt) < time.Second && now.After(h.lastAt.Add(-time.Second)) {
		h.lastAt = now
		return
	}
	m.pushLocked()
	h.lastKey, h.lastAt = key, now
}

// Undo goes back one step; it reports false when there is nothing to undo.
func (m *Model) Undo() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := &m.hist
	if len(h.undo) == 0 {
		return false
	}
	h.redo = append(h.redo, m.memoLocked())
	s := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	h.lastKey = ""
	m.restoreLocked(s)
	return true
}

// Redo repeats a step that was undone.
func (m *Model) Redo() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := &m.hist
	if len(h.redo) == 0 {
		return false
	}
	h.undo = append(h.undo, m.memoLocked())
	s := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	h.lastKey = ""
	m.restoreLocked(s)
	return true
}

func (m *Model) CanUndo() bool { m.mu.Lock(); defer m.mu.Unlock(); return len(m.hist.undo) > 0 }
func (m *Model) CanRedo() bool { m.mu.Lock(); defer m.mu.Unlock(); return len(m.hist.redo) > 0 }

// ClearHistory forgets every undo step (used after a project is loaded).
func (m *Model) ClearHistory() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hist = history{}
}
