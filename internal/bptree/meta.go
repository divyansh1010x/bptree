package bptree

import (
	"encoding/gob"
	"os"
)

type Meta struct {
    Root     int64 // page id (pid)
    Order    int
    NextPage int64 // next free pid
}

func SaveMeta(path string, meta *Meta) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := gob.NewEncoder(f)
	return enc.Encode(meta)
}

func LoadMeta(path string) (*Meta, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := gob.NewDecoder(f)
	var meta Meta
	if err := dec.Decode(&meta); err != nil {
		return nil, err
	}
	return &meta, nil
}
