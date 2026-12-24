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
	patch             *nodePatch // when set, this step only touched a few vertices and holds just those (the rest is nil)
	nodes             map[int]DataNode
	tris              map[int]Triangle
	nextNode, nextTri int
	mats              []*Material
	links             map[int]Link
	nextLink          int
}

// nodePatch is a small undo step: how a handful of vertices looked before a change (or that they did not exist yet).
// Adding or moving a few vertices of a big model would otherwise copy the whole model for every step.
type nodePatch struct {
	ids      []int
	old      []DataNode
	had      []bool
	nextNode int
}

type history struct {
	undo, redo []*memo
	lastKey    string
	lastAt     time.Time
}

func (m *Model) memoLocked() *memo {
	s := &memo{nodes: make(map[int]DataNode, len(m.Nodes)), tris: make(map[int]Triangle, len(m.Triangles)), nextNode: m.NextNode, nextTri: m.NextTri, mats: append([]*Material(nil), m.Mats...), nextLink: m.NextLink}
	if len(m.Links) > 0 {
		s.links = make(map[int]Link, len(m.Links))
		for k, l := range m.Links {
			s.links[k] = l.clone()
		}
	}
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
	m.Links, m.NextLink = nil, s.nextLink
	if len(s.links) > 0 {
		m.Links = make(map[int]*Link, len(s.links))
		for k, l := range s.links {
			l := l.clone()
			m.Links[k] = &l
		}
	}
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

// pushNodesLocked is pushLocked for a change that only touches the given vertices (they may not exist yet: an add). The
// step holds only those vertices, so it costs the same on a model of any size.
func (m *Model) pushNodesLocked(ids []int) {
	h := &m.hist
	p := &nodePatch{ids: append([]int(nil), ids...), old: make([]DataNode, len(ids)), had: make([]bool, len(ids)), nextNode: m.NextNode}
	for i, id := range p.ids {
		if n := m.Nodes[id]; n != nil {
			p.old[i], p.had[i] = *n, true
		}
	}
	h.undo = append(h.undo, &memo{patch: p})
	if len(h.undo) > historyLimit {
		h.undo = append(h.undo[:0], h.undo[len(h.undo)-historyLimit:]...)
	}
	h.redo = nil
	h.lastKey = ""
}

// applyPatchLocked puts the patched vertices back as they were and returns the patch that undoes that again.
func (m *Model) applyPatchLocked(p *nodePatch) *nodePatch {
	inv := &nodePatch{ids: p.ids, old: make([]DataNode, len(p.ids)), had: make([]bool, len(p.ids)), nextNode: m.NextNode}
	for i, id := range p.ids {
		n := m.Nodes[id]
		if n != nil {
			inv.old[i], inv.had[i] = *n, true
		}
		switch {
		case p.had[i] && n != nil:
			*n = p.old[i]
		case p.had[i]:
			c := p.old[i]
			m.Nodes[id] = &c
		case n != nil:
			delete(m.Nodes, id)
		}
	}
	m.NextNode = p.nextNode
	m.rev++
	return inv
}

// trimMeshLocked forgets the oldest undo steps while the mesh copies they hold are over historyElementBudget.
func (m *Model) trimMeshLocked() {
	h := &m.hist
	total, keep := 0, 0
	for i := len(h.undo) - 1; i >= 0; i-- {
		total += len(h.undo[i].nodes) + len(h.undo[i].tris) + len(h.undo[i].links)
		if p := h.undo[i].patch; p != nil {
			total += len(p.ids)
		}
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

// CheckpointNodes is Checkpoint for an edit that only changes the given vertices (a drag of a selection): the step
// holds just those vertices, so it stays quick on a big model.
func (m *Model) CheckpointNodes(ids []int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushNodesLocked(ids)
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
	s := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	h.lastKey = ""
	if s.patch != nil {
		h.redo = append(h.redo, &memo{patch: m.applyPatchLocked(s.patch)})
		return true
	}
	h.redo = append(h.redo, m.memoLocked())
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
	s := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	h.lastKey = ""
	if s.patch != nil {
		h.undo = append(h.undo, &memo{patch: m.applyPatchLocked(s.patch)})
		return true
	}
	h.undo = append(h.undo, m.memoLocked())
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

// fullMemoBeforeLocked builds a whole-model copy of how the model looked before undo step i, for steps that only hold
// a few vertices.
func (m *Model) fullMemoBeforeLocked(i int) *memo {
	h := &m.hist
	k := i + 1
	for k < len(h.undo) && h.undo[k].patch != nil {
		k++
	}
	var base *memo
	if k < len(h.undo) {
		b := *h.undo[k]
		b.nodes = make(map[int]DataNode, len(b.nodes))
		for id, n := range h.undo[k].nodes {
			b.nodes[id] = n
		}
		base = &b
	} else {
		base = m.memoLocked()
	}
	for j := k - 1; j >= i; j-- {
		p := h.undo[j].patch
		for x, id := range p.ids {
			if p.had[x] {
				base.nodes[id] = p.old[x]
			} else {
				delete(base.nodes, id)
			}
		}
		base.nextNode = p.nextNode
	}
	return base
}
