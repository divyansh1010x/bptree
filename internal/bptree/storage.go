package bptree

import (
	"encoding/gob"
	"os"
	"sync"
)

type Storage struct {
	file *os.File
	mu   sync.Mutex // Add mutex
}

func NewStorage(path string) (*Storage, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, err
	}
	return &Storage{file: f}, nil
}

// Write a node at given page offset
func (s *Storage) WriteNode(offset int64, node *Node) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.file.Seek(offset, 0)
	enc := gob.NewEncoder(s.file)
	return enc.Encode(node)
}

// Read a node from given offset
func (s *Storage) ReadNode(offset int64) (*Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.file.Seek(offset, 0)
	dec := gob.NewDecoder(s.file)
	var node Node
	if err := dec.Decode(&node); err != nil {
		return nil, err
	}
	return &node, nil
}
