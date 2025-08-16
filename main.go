package main

import (
	"bptree/internal/bptree"
	"bptree/internal/utilities"
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	metaPath := "index.meta"
	indexPath := "index.db"
	var tree *bptree.BPTree
	var storage *bptree.Storage

	storage, _ = bptree.NewStorage(indexPath)
	meta, err := bptree.LoadMeta(metaPath)
	if err == nil {
		tree = bptree.NewBPTreeWithMeta(storage, meta.Root, meta.Order, meta.NextPage)
	} else {
		tree = bptree.NewBPTree(storage, 4)
		bptree.SaveMeta(metaPath, &bptree.Meta{
			Root:     tree.Root(),
			Order:    4,
			NextPage: tree.NextPage(),
		})
	}

	fmt.Println("B+ Tree CLI started. Type 'insert <key> <val>', 'query <key>', 'range <start> <end>', 'build <datasetPath>', 'clear', or 'exit'.")

	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("> ")
		line, _ := reader.ReadString('\n')
		line = strings.TrimSpace(line)

		if line == "exit" {
			fmt.Println("Exiting.")
			break
		}

		if line == "clear" {
			os.Remove(indexPath)
			os.Remove(metaPath)
			fmt.Println("Index cleared.")
			storage, _ = bptree.NewStorage(indexPath)
			tree = bptree.NewBPTree(storage, 4)
			bptree.SaveMeta(metaPath, &bptree.Meta{
				Root:     tree.Root(),
				Order:    4,
				NextPage: tree.NextPage(),
			})
			continue
		}

		parts := strings.Split(line, " ")
		if len(parts) == 0 {
			continue
		}

		switch parts[0] {
		case "insert":
			if len(parts) < 3 {
				fmt.Println("Usage: insert <key> <val>")
				continue
			}
			var key int
			fmt.Sscanf(parts[1], "%d", &key)
			val := parts[2]
			_, latency := utilities.MeasureLatency(func() any {
				tree.Insert(key, val)
				return nil
			})

			bptree.SaveMeta(metaPath, &bptree.Meta{
				Root:     tree.Root(),
				Order:    tree.Order(),
				NextPage: tree.NextPage(),
			})
			fmt.Printf("Inserted %d -> %s (took %d ms)\n", key, val, latency)

		case "query":
			if len(parts) < 2 {
				fmt.Println("Usage: query <key>")
				continue
			}
			var key int
			fmt.Sscanf(parts[1], "%d", &key)

			result, latency := utilities.MeasureLatency(func() utilities.SearchResult {
				val, found := tree.Search(key)
				return utilities.SearchResult{Value: val, Found: found}
			})

			if result.Found {
				fmt.Println("Found:", result.Value, "(Latency:", latency, ")")
			} else {
				fmt.Println("Not found (Latency:", latency, ")")
			}

		case "build":
			if len(parts) < 2 {
				fmt.Println("Usage: build <datasetPath>")
				continue
			}
			datasetPath := parts[1]

			// Measure build latency
			err, latency := utilities.MeasureLatency(func() error {
				return tree.BuildIndex(datasetPath, 8) // 8 workers
			})

			if err != nil {
				fmt.Println("Build failed:", err)
			} else {
				bptree.SaveMeta(metaPath, &bptree.Meta{
					Root:     tree.Root(),
					Order:    tree.Order(),
					NextPage: tree.NextPage(),
				})

				// Disk usage
				size, _ := utilities.IndexSizeOnDisk(indexPath)

				fmt.Println("Bulk index build complete.")
				fmt.Printf("⏱ Build Time: %d ms\n", latency)
				fmt.Printf("💾 Index File Size: %d bytes (%.2f MB)\n", size, float64(size)/(1024*1024))
				fmt.Printf("📌 Meta Info -> Root: %d, Order: %d, NextPage: %d\n", tree.Root(), tree.Order(), tree.NextPage())
			}

		default:
			fmt.Println("Unknown command:", parts[0])
		}
	}
}
