package backend

import (
	"ant-chrome/backend/internal/backup"
	"ant-chrome/backend/internal/database"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	backupScopeFull              = "full"
	backupScopeProfiles          = "profiles"
	backupScopeProxiesExtensions = "proxies_extensions"
)

func backupScopeFromInput(input map[string]string) (string, error) {
	raw := strings.ToLower(strings.TrimSpace(input["scope"]))
	switch raw {
	case "":
		return "", nil
	case backupScopeFull:
		return backupScopeFull, nil
	case backupScopeProfiles, "profile":
		return backupScopeProfiles, nil
	case backupScopeProxiesExtensions, "proxies-extensions", "proxies_and_extensions":
		return backupScopeProxiesExtensions, nil
	default:
		return "", fmt.Errorf("不支持的备份范围: %s", raw)
	}
}

func backupPackageDefaultNameForScope(scope string, profileNames []string, now time.Time) string {
	switch scope {
	case backupScopeProfiles:
		return backupProfilePackageFileName(profileNames, now, false)
	case backupScopeProxiesExtensions:
		return fmt.Sprintf("ant-chrome-proxies-extensions-%s.zip", now.Format("20060102-150405"))
	default:
		return backupPackageDefaultName(false, nil, now)
	}
}

func backupTemporaryPackageNameForScope(scope string, profileNames []string, now time.Time) string {
	switch scope {
	case backupScopeProfiles:
		return backupProfilePackageFileName(profileNames, now, true)
	case backupScopeProxiesExtensions:
		return fmt.Sprintf("ant-chrome-proxies-extensions-%s.zip", now.Format("20060102-150405.000000000"))
	default:
		return backupTemporaryPackageName(false, nil, now)
	}
}

func (a *App) backupExportProxiesAndExtensionsPackageToPath(savePath string) (map[string]interface{}, error) {
	if strings.TrimSpace(savePath) == "" {
		return nil, fmt.Errorf("backup export path is empty")
	}
	if a.db == nil || a.db.GetConn() == nil {
		return nil, fmt.Errorf("数据库未初始化，无法导出代理与插件")
	}

	a.backupEmitExportProgress("preparing", 8, "正在准备代理与插件数据...")
	if err := a.backupCheckpointSQLiteWAL(); err != nil {
		a.backupEmitExportProgress("error", 100, fmt.Sprintf("代理与插件备份失败: %v", err))
		return nil, err
	}

	stageRoot, err := os.MkdirTemp("", "ant-chrome-proxies-extensions-")
	if err != nil {
		a.backupEmitExportProgress("error", 100, fmt.Sprintf("创建临时备份目录失败: %v", err))
		return nil, fmt.Errorf("创建临时备份目录失败: %w", err)
	}
	defer os.RemoveAll(stageRoot)

	stageDBPath := filepath.Join(stageRoot, "app.db")
	if err := a.backupCreateProxiesAndExtensionsDB(stageDBPath); err != nil {
		a.backupEmitExportProgress("error", 100, fmt.Sprintf("整理代理与插件数据库失败: %v", err))
		return nil, err
	}

	entries := []backup.ScopeEntry{
		{
			ID:          "database_sqlite_main",
			Category:    backup.CategoryAppData,
			EntryType:   backup.EntryTypeFile,
			Required:    true,
			SourcePath:  stageDBPath,
			ArchivePath: "payload/app/database/app.db",
			Exists:      true,
			Description: "SQLite 数据库（仅保留代理与扩展表）",
		},
	}

	extensionsSrc := a.resolveAppPath("data/extensions")
	if info, statErr := os.Stat(extensionsSrc); statErr == nil && info.IsDir() {
		stageDataDir := filepath.Join(stageRoot, "data")
		stageExtensionsDir := filepath.Join(stageDataDir, "extensions")
		stats := &backupMergeStats{}
		if err := backupSyncDir(extensionsSrc, stageExtensionsDir, stats, func(rel string) bool {
			normalized := strings.TrimPrefix(filepath.ToSlash(rel), "/")
			return normalized == ".delete-staging" || strings.HasPrefix(normalized, ".delete-staging/") || strings.EqualFold(filepath.Base(normalized), ".DS_Store")
		}); err != nil {
			a.backupEmitExportProgress("error", 100, fmt.Sprintf("复制插件目录失败: %v", err))
			return nil, fmt.Errorf("复制插件目录失败: %w", err)
		}
		entries = append([]backup.ScopeEntry{
			{
				ID:          "app_data_root",
				Category:    backup.CategoryAppData,
				EntryType:   backup.EntryTypeDir,
				Required:    false,
				SourcePath:  stageDataDir,
				ArchivePath: "payload/app/data/",
				Exists:      true,
				Description: "仅包含浏览器扩展目录（data/extensions）",
			},
		}, entries...)
	}

	scope := backup.Scope{
		Format:          backup.PackageFormat,
		ManifestVersion: backup.ManifestVersion,
		AppRoot:         a.appStateRootAbs(),
		Entries:         entries,
	}
	manifest := backup.BuildManifest(scope, a.appName(), a.appVersion(), time.Now())
	manifest.PackageType = backupScopeProxiesExtensions

	a.backupEmitExportProgress("preparing", 15, "开始写入代理与插件备份包...")
	includedEntries, skippedEntries, fileCount, err := backupWritePackageZip(savePath, scope, manifest, a.backupEmitExportProgressMeta)
	if err != nil {
		a.backupEmitExportProgress("error", 100, fmt.Sprintf("代理与插件备份失败: %v", err))
		return nil, err
	}
	a.backupEmitExportProgress("done", 100, "代理与插件备份完成")

	return map[string]interface{}{
		"cancelled":       false,
		"zipPath":         savePath,
		"includedEntries": includedEntries,
		"skippedEntries":  skippedEntries,
		"fileCount":       fileCount,
		"packageType":     backupScopeProxiesExtensions,
		"message":         "代理与插件备份完成",
	}, nil
}

func (a *App) backupCreateProxiesAndExtensionsDB(stageDBPath string) error {
	if a.db == nil || a.db.GetConn() == nil {
		return fmt.Errorf("数据库未初始化")
	}
	escaped := strings.ReplaceAll(stageDBPath, "'", "''")
	if _, err := a.db.GetConn().Exec(fmt.Sprintf(`VACUUM INTO '%s'`, escaped)); err != nil {
		return fmt.Errorf("快照数据库失败: %w", err)
	}

	staged, err := database.NewDB(stageDBPath)
	if err != nil {
		return fmt.Errorf("打开快照数据库失败: %w", err)
	}
	defer staged.Close()

	rows, err := staged.GetConn().Query(`SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		return fmt.Errorf("读取快照表列表失败: %w", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if scanErr := rows.Scan(&name); scanErr != nil {
			rows.Close()
			return scanErr
		}
		tables = append(tables, name)
	}
	if err := rows.Close(); err != nil {
		return err
	}

	keepTables := map[string]bool{
		"browser_proxies":    true,
		"browser_extensions": true,
		"schema_migrations":  true,
		"sqlite_sequence":    true,
	}
	for _, tableName := range tables {
		if keepTables[tableName] {
			continue
		}
		quoted := `"` + strings.ReplaceAll(tableName, `"`, `""`) + `"`
		if _, err := staged.GetConn().Exec(`DELETE FROM ` + quoted); err != nil {
			return fmt.Errorf("清理非代理插件表 %s 失败: %w", tableName, err)
		}
	}
	if _, err := staged.GetConn().Exec(`VACUUM`); err != nil {
		return fmt.Errorf("压缩快照数据库失败: %w", err)
	}
	return nil
}
