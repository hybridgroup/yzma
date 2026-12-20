package mtmd

import (
	"fmt"
	"sync"

	"github.com/hybridgroup/yzma/pkg/loader"
)

var evalChunksLocks sync.Map

// Load loads the shared mtmd library from the specified path.
func Load(path string) error {
	lib, err := loader.LoadLibrary(path, "mtmd")
	if err != nil {
		return err
	}

	if err := loadFuncs(lib); err != nil {
		return err
	}

	if err := loadBitmapFuncs(lib); err != nil {
		return err
	}

	if err := loadChunkFuncs(lib); err != nil {
		return err
	}

	if err := loadChunkHelperFuncs(lib); err != nil {
		return err
	}

	if err := loadVideoFuncs(lib); err != nil {
		return err
	}

	if err := loadMediaFuncs(lib); err != nil {
		return err
	}

	if err := loadBatchFuncs(lib); err != nil {
		return err
	}

	if err := loadBatchTransferFuncs(lib); err != nil {
		return err
	}

	if err := loadCapabilityFuncs(lib); err != nil {
		return err
	}

	if err := loadAudioStreamFuncs(lib); err != nil {
		return err
	}

	if err := loadResamplerFuncs(lib); err != nil {
		return err
	}

	if err := loadGenAudioFuncs(lib); err != nil {
		return err
	}

	return nil
}

func loadError(name string, err error) error {
	return fmt.Errorf("could not load %q: %w", name, err)
}
