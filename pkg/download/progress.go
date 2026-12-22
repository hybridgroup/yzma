package download

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hashicorp/go-getter"
)

// ProgressTracker shows download progress in the terminal.
// You can override it with your own implementation if needed.
// By default, it prints progress to stdout.
// See https://pkg.go.dev/github.com/hashicorp/go-getter#ProgressTracker
var ProgressTracker = DefaultProgressTracker()

// DefaultProgressTracker returns the default ProgressTracker that prints download progress to stdout.
func DefaultProgressTracker() getter.ProgressTracker {
	progFunc := func(src string, currentSize int64, totalSize int64, mibPerSec float64, complete bool) {
		if totalSize <= 0 {
			fmt.Printf("\r%d MiB (%.2f MiB/s)\033[K", currentSize/mib, mibPerSec)
			if complete {
				fmt.Println()
			}
			return
		}
		pct := float64(currentSize) / float64(totalSize) * 100
		if pct < 0 {
			pct = 0
		} else if pct > 100 {
			pct = 100
		}
		bar := int(pct / 2)
		if bar < 0 {
			bar = 0
		} else if bar > 50 {
			bar = 50
		}
		fmt.Printf("\r[%-50s] %6.1f%% - %d/%d MiB (%.2f MiB/s)\033[K", strings.Repeat("#", bar)+strings.Repeat(".", 50-bar), pct, currentSize/mib, totalSize/mib, mibPerSec)
		if complete {
			fmt.Println()
		}
	}

	return &progressReader{progress: progFunc}
}

type progressFunc func(src string, currentSize int64, totalSize int64, mibPerSec float64, complete bool)

type progressReader struct {
	src          string
	initialSize  int64
	currentSize  int64
	totalSize    int64
	lastReported int64
	startTime    time.Time
	reader       io.ReadCloser
	progress     progressFunc
}

func (pr *progressReader) TrackProgress(src string, currentSize, totalSize int64, stream io.ReadCloser) io.ReadCloser {
	if totalSize > 0 && currentSize == totalSize {
		return nil
	}

	return &progressReader{
		src:          src,
		initialSize:  currentSize,
		currentSize:  currentSize,
		totalSize:    totalSize,
		lastReported: currentSize,
		startTime:    time.Now(),
		reader:       stream,
		progress:     pr.progress,
	}
}

const (
	mib    = 1024 * 1024
	mib100 = mib * 100
)

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.reader.Read(p)
	pr.currentSize += int64(n)

	if pr.progress != nil && pr.currentSize-pr.lastReported >= mib100 {
		pr.lastReported = pr.currentSize
		pr.progress(pr.src, pr.currentSize, pr.totalSize, pr.mibPerSec(), false)
	}

	return n, err
}

func (pr *progressReader) Close() error {
	if pr.progress != nil {
		pr.progress(pr.src, pr.currentSize, pr.totalSize, pr.mibPerSec(), true)
	}

	return pr.reader.Close()
}

func (pr *progressReader) mibPerSec() float64 {
	elapsed := time.Since(pr.startTime).Seconds()
	if elapsed == 0 {
		return 0
	}

	return float64(pr.currentSize-pr.initialSize) / mib / elapsed
}
