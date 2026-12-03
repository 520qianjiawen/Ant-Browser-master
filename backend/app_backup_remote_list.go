package backend

import (
	"ant-chrome/backend/internal/backup/channels"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	remoteMetadataFetchConcurrency = 4
	remoteMetadataFetchTimeout     = 8 * time.Second
	remoteMetadataMaxBytes         = 1 << 20
)

type remoteBackupMetadataCacheEntry struct {
	Available    bool
	PackageType  string
	ProfileCount int
	ProfileNames []string
}

func (a *App) backupBuildRemoteHistoryEntries(
	ctx context.Context,
	client channels.Client,
	channelID string,
	items []channels.File,
	requireCompanion bool,
) []map[string]interface{} {
	metadataFiles := make(map[string]channels.File)
	zipItems := make([]channels.File, 0, len(items))
	seen := make(map[string]struct{}, len(items))

	for _, item := range items {
		name := strings.TrimSpace(item.Name)
		if item.Directory || name == "" || strings.EqualFold(name, ".uploading") {
			continue
		}
		lowerName := strings.ToLower(name)
		if strings.HasSuffix(lowerName, ".json") {
			stem := strings.TrimSuffix(lowerName, ".json")
			if stem != "" {
				metadataFiles[stem] = item
			}
			continue
		}
		if !strings.HasSuffix(lowerName, ".zip") {
			continue
		}
		if _, exists := seen[lowerName]; exists {
			continue
		}
		seen[lowerName] = struct{}{}
		item.Name = name
		zipItems = append(zipItems, item)
	}

	resolved := make([]remoteBackupMetadataCacheEntry, len(zipItems))
	var wg sync.WaitGroup
	sem := make(chan struct{}, remoteMetadataFetchConcurrency)

	for i, item := range zipItems {
		stem := strings.TrimSuffix(strings.ToLower(item.Name), ".zip")
		metaFile, hasMeta := metadataFiles[stem]
		cacheKey := remoteMetadataCacheKey(channelID, item, metaFile, hasMeta)

		if cached, ok := a.getRemoteMetadataCache(cacheKey); ok {
			resolved[i] = cached
			continue
		}
		if requireCompanion && !hasMeta {
			entry := inferRemotePackageInfoFromFilename(item.Name)
			a.setRemoteMetadataCache(cacheKey, entry)
			resolved[i] = entry
			continue
		}
		if client == nil || ctx.Err() != nil {
			resolved[i] = inferRemotePackageInfoFromFilename(item.Name)
			continue
		}

		wg.Add(1)
		go func(idx int, zipItem channels.File, companion channels.File, companionExists bool, key string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				resolved[idx] = inferRemotePackageInfoFromFilename(zipItem.Name)
				return
			}

			metaName := backupMetadataPath(zipItem.Name)
			if companionExists && strings.TrimSpace(companion.Name) != "" {
				metaName = strings.TrimSpace(companion.Name)
			}

			entry, shouldCache := fetchRemoteBackupMetadataEntry(ctx, client, zipItem.Name, metaName)
			if shouldCache {
				a.setRemoteMetadataCache(key, entry)
			}
			resolved[idx] = entry
		}(i, item, metaFile, hasMeta, cacheKey)
	}
	wg.Wait()

	result := make([]map[string]interface{}, 0, len(zipItems))
	for i, item := range zipItems {
		info := resolved[i]
		entry := map[string]interface{}{
			"name":              item.Name,
			"size":              item.Size,
			"modifiedAt":        item.ModifiedAt,
			"metadataAvailable": info.Available,
		}
		if info.PackageType != "" {
			entry["packageType"] = info.PackageType
		}
		if info.ProfileCount > 0 {
			entry["profileCount"] = info.ProfileCount
		}
		if len(info.ProfileNames) > 0 {
			entry["profileNames"] = info.ProfileNames
		}
		result = append(result, entry)
	}
	return result
}

func remoteMetadataCacheKey(channelID string, zipItem channels.File, metaFile channels.File, hasMeta bool) string {
	if hasMeta {
		return fmt.Sprintf("%s|%s|%d|%s|%d|%s", channelID, zipItem.Name, zipItem.Size, zipItem.ModifiedAt, metaFile.Size, metaFile.ModifiedAt)
	}
	return fmt.Sprintf("%s|%s|%d|%s", channelID, zipItem.Name, zipItem.Size, zipItem.ModifiedAt)
}

func (a *App) getRemoteMetadataCache(key string) (remoteBackupMetadataCacheEntry, bool) {
	a.remoteMetadataMu.Lock()
	defer a.remoteMetadataMu.Unlock()
	if a.remoteMetadataCache == nil {
		return remoteBackupMetadataCacheEntry{}, false
	}
	entry, ok := a.remoteMetadataCache[key]
	return entry, ok
}

func (a *App) setRemoteMetadataCache(key string, entry remoteBackupMetadataCacheEntry) {
	a.remoteMetadataMu.Lock()
	defer a.remoteMetadataMu.Unlock()
	if a.remoteMetadataCache == nil {
		a.remoteMetadataCache = make(map[string]remoteBackupMetadataCacheEntry)
	}
	a.remoteMetadataCache[key] = entry
}

func fetchRemoteBackupMetadataEntry(ctx context.Context, client channels.Client, zipName, metaName string) (remoteBackupMetadataCacheEntry, bool) {
	dlCtx, cancel := context.WithTimeout(ctx, remoteMetadataFetchTimeout)
	defer cancel()

	tmpFile, err := os.CreateTemp("", "ant-remote-meta-*.json")
	if err != nil {
		return inferRemotePackageInfoFromFilename(zipName), false
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(tmpPath) }()

	if err := client.Download(dlCtx, metaName, tmpPath); err != nil {
		if ctx.Err() != nil {
			return inferRemotePackageInfoFromFilename(zipName), false
		}
		return inferRemotePackageInfoFromFilename(zipName), true
	}

	info, err := os.Stat(tmpPath)
	if err != nil || info.Size() > remoteMetadataMaxBytes {
		return inferRemotePackageInfoFromFilename(zipName), true
	}

	raw, err := os.ReadFile(tmpPath)
	if err != nil {
		return inferRemotePackageInfoFromFilename(zipName), false
	}

	var meta backupMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return inferRemotePackageInfoFromFilename(zipName), true
	}
	if strings.TrimSpace(meta.Format) != "ant-chrome-backup-metadata" {
		return inferRemotePackageInfoFromFilename(zipName), true
	}

	names := normalizeRemoteProfileNames(meta.ProfileNames)
	profileCount := meta.ProfileCount
	if profileCount <= 0 && len(names) > 0 {
		profileCount = len(names)
	}

	packageType := strings.TrimSpace(meta.PackageType)
	if packageType == "" {
		if profileCount > 0 || len(names) > 0 {
			packageType = "profile"
		} else {
			packageType = "full"
		}
	}

	return remoteBackupMetadataCacheEntry{
		Available:    true,
		PackageType:  packageType,
		ProfileCount: profileCount,
		ProfileNames: names,
	}, true
}

func normalizeRemoteProfileNames(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func inferRemotePackageInfoFromFilename(fileName string) remoteBackupMetadataCacheEntry {
	lower := strings.ToLower(strings.TrimSpace(fileName))
	switch {
	case strings.HasPrefix(lower, "ant-chrome-proxies-extensions-"):
		return remoteBackupMetadataCacheEntry{PackageType: backupScopeProxiesExtensions}
	case strings.HasPrefix(lower, "ant-chrome-profile-backup-single-"):
		return remoteBackupMetadataCacheEntry{PackageType: "profile", ProfileCount: 1}
	case strings.HasPrefix(lower, "ant-chrome-profile-backup-"):
		return remoteBackupMetadataCacheEntry{PackageType: "profile"}
	case strings.HasPrefix(lower, "ant-chrome-backup-"):
		return remoteBackupMetadataCacheEntry{PackageType: "full"}
	default:
		return remoteBackupMetadataCacheEntry{}
	}
}
