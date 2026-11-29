package composition

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"time"
)

const developmentAssetFileLimit = 4096
const developmentAssetEntryLimit = 8192
const developmentAssetDepthLimit = 32
const developmentAssetSingleLimit int64 = 8 * 1024 * 1024
const developmentAssetTotalLimit int64 = 64 * 1024 * 1024

type developmentAsset struct {
	raw      []byte
	modified time.Time
}

func readDevelopmentAsset(root *os.Root, name string, remaining int64) (developmentAsset, error) {
	file, err := root.Open(name)
	if err != nil {
		return developmentAsset{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return developmentAsset{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > developmentAssetSingleLimit || info.Size() > remaining {
		return developmentAsset{}, errors.New("development build byte budget exceeded")
	}
	limit := min(developmentAssetSingleLimit, remaining)
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return developmentAsset{}, err
	}
	if int64(len(raw)) > limit {
		return developmentAsset{}, errors.New("development build grew beyond byte budget")
	}
	return developmentAsset{raw: raw, modified: info.ModTime()}, nil
}

func captureDevelopmentAssets(root *os.Root) (map[string]developmentAsset, error) {
	assets := make(map[string]developmentAsset)
	var total int64
	entries := 1 // The root itself consumes one entry.
	var visit func(string, int) error
	visit = func(directory string, depth int) error {
		if depth > developmentAssetDepthLimit {
			return errors.New("development build directory depth exceeded")
		}
		dir, err := root.Open(directory)
		if err != nil {
			return err
		}
		defer dir.Close()
		for {
			// Never use WalkDir/ReadDir(-1): they enumerate an entire directory
			// before its visitor can enforce the global memory/entry budget.
			batch, readErr := dir.ReadDir(min(64, developmentAssetEntryLimit-entries+1))
			entries += len(batch)
			if entries > developmentAssetEntryLimit {
				return errors.New("development build entry budget exceeded")
			}
			for _, entry := range batch {
				name := path.Join(directory, entry.Name())
				if !fs.ValidPath(name) || entry.Type()&os.ModeSymlink != 0 {
					return errors.New("development build contains an invalid or symbolic path")
				}
				if entry.IsDir() {
					if err := visit(name, depth+1); err != nil {
						return err
					}
					continue
				}
				if !entry.Type().IsRegular() || len(assets) >= developmentAssetFileLimit {
					return errors.New("development build file budget exceeded")
				}
				asset, err := readDevelopmentAsset(root, name, developmentAssetTotalLimit-total)
				if err != nil {
					return err
				}
				total += int64(len(asset.raw))
				assets[name] = asset
			}
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			if readErr != nil {
				return readErr
			}
			if len(batch) == 0 {
				return errors.New("development directory enumeration made no progress")
			}
		}
	}
	err := visit(".", 0)
	if err != nil {
		return nil, err
	}
	if _, ok := assets["index.html"]; !ok {
		return nil, errors.New("development build index missing")
	}
	return assets, nil
}

// Builds may run in parallel with a live preview. Retain one bounded immutable
// byte inventory, and fail startup if another build changes it while captured.
func freezeDevelopmentAssets(root *os.Root) (map[string]developmentAsset, error) {
	first, err := captureDevelopmentAssets(root)
	if err != nil {
		return nil, err
	}
	second, err := captureDevelopmentAssets(root)
	if err != nil {
		return nil, err
	}
	if len(first) != len(second) {
		return nil, errors.New("development build changed during capture")
	}
	for name, asset := range first {
		other, exists := second[name]
		if !exists || !bytes.Equal(asset.raw, other.raw) {
			return nil, errors.New("development build changed during capture")
		}
	}
	return first, nil
}
