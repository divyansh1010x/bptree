package bptree

import (
	"bufio"
	"encoding/csv"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"fmt"
)

// BPTree represents a disk-backed B+ Tree with paged storage.
type BPTree struct {
	storage   *Storage
	root      int64
	order     int
	nextPage  int64
	nodeLocks sync.Map // map[int64]*sync.RWMutex for fine-grained locking
}

// NewBPTree creates a new B+ Tree with a fresh root node.
func NewBPTree(storage *Storage, order int) *BPTree {
	root := &Node{IsLeaf: true}
	storage.WriteNode(0, root)
	return &BPTree{
		storage:  storage,
		root:     0,
		order:    order,
		nextPage: PageSize,
	}
}

// getNodeLock returns a RWMutex for a given node page id.
func (t *BPTree) getNodeLock(pid int64) *sync.RWMutex {
	lock, _ := t.nodeLocks.LoadOrStore(pid, &sync.RWMutex{})
	return lock.(*sync.RWMutex)
}

// Insert inserts a key-value pair into the B+ Tree, splitting nodes as needed.
func (t *BPTree) Insert(key int, value string) error {
	return t.insertRecursive(t.root, key, value)
}

// insertRecursive inserts into the tree, splitting nodes as needed.
func (t *BPTree) insertRecursive(pid int64, key int, value string) error {
	lock := t.getNodeLock(pid)
	lock.Lock()
	defer lock.Unlock()

	node, err := t.storage.ReadNode(pid)
	if err != nil {
		return err
	}

	if node.IsLeaf {
		// Insert in sorted order
		i := sort.SearchInts(node.Keys, key)
		if i < len(node.Keys) && node.Keys[i] == key {
			node.Values[i] = value // update
		} else {
			node.Keys = append(node.Keys, 0)
			node.Values = append(node.Values, "")
			copy(node.Keys[i+1:], node.Keys[i:])
			copy(node.Values[i+1:], node.Values[i:])
			node.Keys[i] = key
			node.Values[i] = value
		}
		if len(node.Keys) > t.order {
			return t.splitLeaf(pid, node)
		}
		return t.storage.WriteNode(pid, node)
	}

	// Internal node: find child
	ci := sort.SearchInts(node.Keys, key)
	var childPid int64
	if ci < len(node.Keys) {
		childPid = node.Children[ci]
	} else {
		childPid = node.Children[len(node.Children)-1]
	}
	if err := t.insertRecursive(childPid, key, value); err != nil {
		return err
	}
	// After insert, check for split in child
	childLock := t.getNodeLock(childPid)
	childLock.RLock()
	child, _ := t.storage.ReadNode(childPid)
	childLock.RUnlock()
	if len(child.Keys) > t.order {
		return t.splitInternal(pid, node, ci)
	}
	return t.storage.WriteNode(pid, node)
}

// splitLeaf splits a leaf node and updates parent.
func (t *BPTree) splitLeaf(pid int64, node *Node) error {
	mid := len(node.Keys) / 2
	newNode := &Node{IsLeaf: true}
	newNode.Keys = append([]int{}, node.Keys[mid:]...)
	newNode.Values = append([]string{}, node.Values[mid:]...)
	newNode.Next = node.Next
	newPid := t.nextPage
	t.nextPage += PageSize

	node.Keys = node.Keys[:mid]
	node.Values = node.Values[:mid]
	node.Next = newPid

	if err := t.storage.WriteNode(pid, node); err != nil {
		return err
	}
	if err := t.storage.WriteNode(newPid, newNode); err != nil {
		return err
	}
	return t.insertInParent(pid, newPid, newNode.Keys[0])
}

// splitInternal splits an internal node and updates parent.
func (t *BPTree) splitInternal(pid int64, node *Node, childIdx int) error {
	mid := len(node.Keys) / 2
	newNode := &Node{IsLeaf: false}
	newNode.Keys = append([]int{}, node.Keys[mid+1:]...)
	newNode.Children = append([]int64{}, node.Children[mid+1:]...)
	newPid := t.nextPage
	t.nextPage += PageSize

	upKey := node.Keys[mid]
	node.Keys = node.Keys[:mid]
	node.Children = node.Children[:mid+1]

	if err := t.storage.WriteNode(pid, node); err != nil {
		return err
	}
	if err := t.storage.WriteNode(newPid, newNode); err != nil {
		return err
	}
	return t.insertInParent(pid, newPid, upKey)
}

// insertInParent inserts a new child into the parent, splitting if needed.
func (t *BPTree) insertInParent(leftPid, rightPid int64, key int) error {
	if leftPid == t.root {
		// Create new root
		newRoot := &Node{IsLeaf: false}
		newRoot.Keys = []int{key}
		newRoot.Children = []int64{leftPid, rightPid}
		newRootPid := t.nextPage
		t.nextPage += PageSize
		if err := t.storage.WriteNode(newRootPid, newRoot); err != nil {
			return err
		}
		t.root = newRootPid
		return nil
	}
	// Find parent (linear scan, could be optimized)
	parentPid, parentIdx := t.findParent(t.root, leftPid)
	lock := t.getNodeLock(parentPid)
	lock.Lock()
	defer lock.Unlock()
	parent, _ := t.storage.ReadNode(parentPid)
	parent.Keys = append(parent.Keys, 0)
	parent.Children = append(parent.Children, 0)
	copy(parent.Keys[parentIdx+1:], parent.Keys[parentIdx:])
	copy(parent.Children[parentIdx+2:], parent.Children[parentIdx+1:])
	parent.Keys[parentIdx] = key
	parent.Children[parentIdx+1] = rightPid
	if len(parent.Keys) > t.order {
		return t.splitInternal(parentPid, parent, parentIdx)
	}
	return t.storage.WriteNode(parentPid, parent)
}

// findParent finds the parent of a given child pid.
func (t *BPTree) findParent(pid, childPid int64) (int64, int) {
	if pid == t.root {
		node, _ := t.storage.ReadNode(pid)
		if node.IsLeaf {
			return 0, 0 // root is leaf, no parent
		}
		for i, c := range node.Children {
			if c == childPid {
				return pid, i
			}
		}
		for _, c := range node.Children {
			p, idx := t.findParent(c, childPid)
			if p != 0 {
				return p, idx
			}
		}
	}
	return 0, 0
}

// Search performs a point query for a key.
func (t *BPTree) Search(key int) (string, bool) {
	if t.root == 0 {
		return "", false
	}

	pid := t.root
	for {
		node, _ := t.storage.ReadNode(pid)
		if node.IsLeaf {
			// Look inside leaf
			for i, k := range node.Keys {
				if k == key {
					return node.Values[i], true
				}
			}
			return "", false
		} else {
			// Internal node: decide which child to follow
			i := 0
			for i < len(node.Keys) && key >= node.Keys[i] {
				i++
			}
			if i >= len(node.Children) {
				// safety guard
				i = len(node.Children) - 1
			}
			pid = node.Children[i]
		}
	}
}


// RangeScan returns all values for keys in [start, end].
func (t *BPTree) RangeScan(start, end int) []string {
	var results []string
	pid := t.root
	// Find first leaf
	for {
		node, _ := t.storage.ReadNode(pid)
		if node.IsLeaf {
			break
		}
		ci := sort.SearchInts(node.Keys, start)
		if ci < len(node.Keys) {
			pid = node.Children[ci]
		} else {
			pid = node.Children[len(node.Children)-1]
		}
	}
	// Scan leaves
	for pid != 0 {
		node, _ := t.storage.ReadNode(pid)
		for i, k := range node.Keys {
			if k >= start && k <= end {
				results = append(results, node.Values[i])
			}
		}
		if len(node.Keys) == 0 || node.Keys[len(node.Keys)-1] > end {
			break
		}
		pid = node.Next
	}
	return results
}

// BuildIndex bulk loads a CSV file using sort-merge and bottom-up construction.
func (t *BPTree) BuildIndex(datasetPath string, workers int) error {
	file, err := os.Open(datasetPath)
	if err != nil {
		return err
	}
	defer file.Close()

	reader := csv.NewReader(bufio.NewReader(file))
	reader.FieldsPerRecord = -1
	var records []record
	first := true
	for {
		r, err := reader.Read()
		if err != nil {
			break
		}
		if first {
			first = false
			continue // skip header
		}
		if len(r) < 2 {
			continue
		}
		key, err := strconv.Atoi(strings.TrimSpace(r[0]))
		if err != nil {
			fmt.Println("Skipping bad key:", r[0])
			continue
		}
		val := strings.TrimSpace(r[1])
		records = append(records, record{key, val})
		if len(records)%10000000 == 0 {
			fmt.Printf("Loaded %d records so far...\n", len(records))
		}
	}

	// Sort records by key
	sort.Slice(records, func(i, j int) bool { return records[i].key < records[j].key })

	fmt.Println("Total records loaded:", len(records))

	// Build leaves in batches
	var leafPids []int64
	batchSize := t.order
	for i := 0; i < len(records); i += batchSize {
		end := i + batchSize
		if end > len(records) {
			end = len(records)
		}
		leaf := &Node{IsLeaf: true}
		for j := i; j < end; j++ {
			leaf.Keys = append(leaf.Keys, records[j].key)
			leaf.Values = append(leaf.Values, records[j].val)
		}
		leaf.Next = 0
		pid := t.nextPage
		t.nextPage += PageSize

		// link leaf nodes
		if len(leafPids) > 0 {
			prevLeaf, _ := t.storage.ReadNode(leafPids[len(leafPids)-1])
			prevLeaf.Next = pid
			t.storage.WriteNode(leafPids[len(leafPids)-1], prevLeaf)
		}

		fmt.Printf("Writing leaf at pid=%d, keys=%v\n", pid, leaf.Keys)
		t.storage.WriteNode(pid, leaf)
		leafPids = append(leafPids, pid)
	}

	// Build internal nodes bottom-up
	for len(leafPids) > 1 {
		var parentPids []int64
		for i := 0; i < len(leafPids); i += batchSize {
			end := i + batchSize
			if end > len(leafPids) {
				end = len(leafPids)
			}
			parent := &Node{IsLeaf: false}
			for j := i; j < end; j++ {
				child, _ := t.storage.ReadNode(leafPids[j])
				if j > i {
					// use first key of each child as separator
					parent.Keys = append(parent.Keys, child.Keys[0])
				}
				parent.Children = append(parent.Children, leafPids[j])
			}
			pid := t.nextPage
			t.nextPage += PageSize

			fmt.Printf("Writing parent at pid=%d, keys=%v, children=%v\n", pid, parent.Keys, parent.Children)
			t.storage.WriteNode(pid, parent)
			parentPids = append(parentPids, pid)
		}
		leafPids = parentPids
	}

	// Set root
	if len(leafPids) == 1 {
		t.root = leafPids[0]
		rootNode, _ := t.storage.ReadNode(t.root)
		fmt.Printf("Root set at pid=%d, keys=%v\n", t.root, rootNode.Keys)
	}

	return nil
}

type record struct {
	key int
	val string
}

// Root returns the root page id.
func (t *BPTree) Root() int64 { return t.root }

// Order returns the tree order.
func (t *BPTree) Order() int { return t.order }

// NextPage returns the next free page id.
func (t *BPTree) NextPage() int64 { return t.nextPage }

// NewBPTreeWithMeta creates a tree from persisted meta.
func NewBPTreeWithMeta(storage *Storage, root int64, order int, nextPage int64) *BPTree {
	return &BPTree{storage: storage, root: root, order: order, nextPage: nextPage}
}
