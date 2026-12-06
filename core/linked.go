package core

import "sort"

// LinkedNodes returns every vertex connected to the seed vertices through faces, seeds included, in ascending order.
// Two vertices are connected when a chain of faces joins them. Seeds that do not exist are ignored.
func (m *Model) LinkedNodes(seed []int) []int {
	m.Lock()
	defer m.Unlock()
	return m.linkedNodes(seed)
}

func (m *Model) linkedNodes(seed []int) []int {
	adj := map[int][]int{}
	for _, t := range m.Triangles {
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			adj[a] = append(adj[a], b)
			adj[b] = append(adj[b], a)
		}
	}
	seen := map[int]bool{}
	var stack []int
	for _, s := range seed {
		if m.Nodes[s] != nil && !seen[s] {
			seen[s] = true
			stack = append(stack, s)
		}
	}
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, w := range adj[v] {
			if !seen[w] && m.Nodes[w] != nil {
				seen[w] = true
				stack = append(stack, w)
			}
		}
	}
	out := make([]int, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

// LinkedTriangles returns every face connected to the seed faces: all faces that can be reached by stepping
// from a face to another one that shares a vertex with it. Seeds are included; the result is in ascending order.
func (m *Model) LinkedTriangles(seed []int) []int {
	m.Lock()
	defer m.Unlock()
	var verts []int
	for _, k := range seed {
		if t := m.Triangles[k]; t != nil {
			verts = append(verts, t.IDs[:]...)
		}
	}
	if len(verts) == 0 {
		return nil
	}
	in := map[int]bool{}
	for _, v := range m.linkedNodes(verts) {
		in[v] = true
	}
	var out []int
	for k, t := range m.Triangles {
		if in[t.IDs[0]] {
			out = append(out, k)
		}
	}
	sort.Ints(out)
	return out
}
