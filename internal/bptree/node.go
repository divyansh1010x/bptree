package bptree

const PageSize = 4096

type NodeType int

const (
    InternalNode NodeType = iota
    LeafNode
)

type Node struct {
    IsLeaf   bool
    Keys     []int
    Values   []string        // only for leaf nodes
    Children []int64         // page offsets (for internal nodes)
    Next     int64           // right-sibling pointer (for leaves)
}
