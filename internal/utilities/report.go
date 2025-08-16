package utilities

import (
	"os"
	"time"
)

type SearchResult struct {
	Value string
	Found bool
}

// IndexSizeOnDisk returns the size of the file at filePath in bytes.
func IndexSizeOnDisk(filePath string) (int64, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// EstimatedFanout calculates the estimated fanout given pageSize and averageKeySize.
func EstimatedFanout(pageSize, averageKeySize int) int {
	if averageKeySize == 0 {
		return 0
	}
	return pageSize / averageKeySize
}

// MeasureLatency wraps a function and returns its result and the elapsed time in milliseconds.
func MeasureLatency[T any](fn func() T) (T, int64) {
	start := time.Now()
	result := fn()
	elapsed := time.Since(start).Milliseconds()
	return result, elapsed
}