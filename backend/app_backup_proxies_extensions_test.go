package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/database"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func newProxiesExtensionsTestApp(t *testing.T, root string) *App {
	t.Helper()
	cfg := config.DefaultConfig()
	app := NewApp(root)
	app.config = cfg
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatalf("mkdir data failed: %v", err)
	}
	db, err := database.NewDB(filepath.Join(root, "data", "app.db"))
	if err != nil {
		t.Fatalf("NewDB failed: %v", err)
	}
	if err := db.Migrate(); err != nil {
		_ = db.Close()
		t.Fatalf("Migrate failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	app.db = db
	app.browserMgr = browser.NewManager(cfg, root)
	conn := db.GetConn()
	app.browserMgr.CoreDAO = browser.NewSQLiteCoreDAO(conn)
	app.browserMgr.ProfileDAO = browser.NewSQLiteProfileDAO(conn)
	app.browserMgr.ProxyDAO = browser.NewSQLiteProxyDAO(conn)
	app.browserMgr.BookmarkDAO = browser.NewSQLiteBookmarkDAO(conn)
	app.browserMgr.GroupDAO = browser.NewSQLiteGroupDAO(conn)
	app.browserMgr.ExtensionDAO = browser.NewSQLiteExtensionDAO(conn)
	return app
}

func TestBackupExportAndImportProxiesAndExtensionsOnly(t *testing.T) {
	srcRoot := t.TempDir()
	srcApp := newProxiesExtensionsTestApp(t, srcRoot)

	extID := "nngceckbapebfimnlniiiahkandclblb"
	if err := os.MkdirAll(filepath.Join(srcRoot, "data", "extensions", extID), 0o755); err != nil {
		t.Fatalf("mkdir src extensions failed: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(srcRoot, "data", "extensions", ".delete-staging", "old"), 0o755); err != nil {
		t.Fatalf("mkdir staging failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(srcRoot, "data", "extensions", extID, "manifest.json"), []byte(`{"manifest_version":3,"name":"TestExt","version":"1.0"}`), 0o644); err != nil {
		t.Fatalf("write ext manifest failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(srcRoot, "data", "extensions", ".delete-staging", "old", "trash.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatalf("write staging file failed: %v", err)
	}

	if err := srcApp.browserMgr.ProxyDAO.Upsert(browser.Proxy{
		ProxyId:     "proxy-test-1",
		ProxyName:   "Test Hy2",
		ProxyConfig: "hysteria2://pass@1.2.3.4:443#Test",
	}); err != nil {
		t.Fatalf("insert proxy failed: %v", err)
	}
	if err := srcApp.browserMgr.ExtensionDAO.Upsert(browser.Extension{
		ExtensionID:  extID,
		Name:         "TestExt",
		Version:      "1.0",
		ManifestJSON: `{"manifest_version":3,"name":"TestExt","version":"1.0"}`,
		InstallDir:   filepath.Join(srcRoot, "data", "extensions", extID),
		InstallMode:  browser.ExtensionInstallModePersistent,
		Enabled:      true,
	}); err != nil {
		t.Fatalf("insert extension failed: %v", err)
	}
	if err := srcApp.browserMgr.ProfileDAO.Upsert(&browser.Profile{
		ProfileId:       "profile-should-not-export",
		ProfileName:     "PrivateProfile",
		UserDataDir:     "profile-should-not-export",
		FingerprintArgs: []string{},
		LaunchArgs:      []string{},
		Tags:            []string{},
		Keywords:        []string{},
	}); err != nil {
		t.Fatalf("insert profile failed: %v", err)
	}

	zipPath := filepath.Join(t.TempDir(), "proxies-extensions.zip")
	res, err := srcApp.backupExportProxiesAndExtensionsPackageToPath(zipPath)
	if err != nil {
		t.Fatalf("export proxies and extensions failed: %v", err)
	}
	if res["packageType"] != backupScopeProxiesExtensions {
		t.Fatalf("packageType = %v, want %q", res["packageType"], backupScopeProxiesExtensions)
	}

	info, err := inspectBackupPackageInfo(zipPath)
	if err != nil {
		t.Fatalf("inspectBackupPackageInfo failed: %v", err)
	}
	if info.PackageType != backupScopeProxiesExtensions {
		t.Fatalf("inspected PackageType = %q, want %q", info.PackageType, backupScopeProxiesExtensions)
	}

	extractRoot, _, err := backupExtractAndValidate(zipPath)
	if err != nil {
		t.Fatalf("backupExtractAndValidate failed: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(extractRoot) })

	if _, err := os.Stat(filepath.Join(extractRoot, "payload", "app", "data", "extensions", ".delete-staging")); !os.IsNotExist(err) {
		t.Fatalf("expected .delete-staging to be excluded from backup")
	}

	// Verify exported SQLite DB contains proxies + extensions and 0 profiles
	exportedDB, err := sql.Open("sqlite", filepath.Join(extractRoot, "payload", "app", "database", "app.db"))
	if err != nil {
		t.Fatalf("open exported db failed: %v", err)
	}
	defer exportedDB.Close()

	var proxyCnt, extCnt, profileCnt int
	_ = exportedDB.QueryRow(`SELECT COUNT(*) FROM browser_proxies`).Scan(&proxyCnt)
	_ = exportedDB.QueryRow(`SELECT COUNT(*) FROM browser_extensions`).Scan(&extCnt)
	_ = exportedDB.QueryRow(`SELECT COUNT(*) FROM browser_profiles`).Scan(&profileCnt)
	if proxyCnt != 1 || extCnt != 1 || profileCnt != 0 {
		t.Fatalf("exported counts = (proxies=%d, exts=%d, profiles=%d), want (1, 1, 0)", proxyCnt, extCnt, profileCnt)
	}

	// Import into a clean target App with its own existing profile
	dstRoot := t.TempDir()
	dstApp := newProxiesExtensionsTestApp(t, dstRoot)

	if err := dstApp.browserMgr.ProfileDAO.Upsert(&browser.Profile{
		ProfileId:       "dst-existing-profile",
		ProfileName:     "Existing",
		UserDataDir:     "dst-existing-profile",
		FingerprintArgs: []string{},
		LaunchArgs:      []string{},
		Tags:            []string{},
		Keywords:        []string{},
	}); err != nil {
		t.Fatalf("insert dst profile failed: %v", err)
	}

	importRes, err := dstApp.backupRestorePackageFromPathLocked(zipPath)
	if err != nil {
		t.Fatalf("backupRestorePackageFromPathLocked failed: %v", err)
	}
	if partial, _ := importRes["partial"].(bool); partial {
		t.Fatalf("unexpected partial import: %#v", importRes)
	}

	proxies, err := dstApp.browserMgr.ProxyDAO.List()
	if err != nil || len(proxies) != 1 || proxies[0].ProxyId != "proxy-test-1" {
		t.Fatalf("restored proxies = %#v, err = %v", proxies, err)
	}
	exts, err := dstApp.browserMgr.ExtensionDAO.List()
	if err != nil || len(exts) != 1 || exts[0].ExtensionID != extID {
		t.Fatalf("restored extensions = %#v, err = %v", exts, err)
	}
	profiles, err := dstApp.browserMgr.ProfileDAO.List()
	if err != nil || len(profiles) != 1 || profiles[0].ProfileId != "dst-existing-profile" {
		t.Fatalf("dst profiles altered = %#v, err = %v", profiles, err)
	}
	if _, err := os.Stat(filepath.Join(dstRoot, "data", "extensions", extID, "manifest.json")); err != nil {
		t.Fatalf("expected extension manifest copied to dst: %v", err)
	}
}
