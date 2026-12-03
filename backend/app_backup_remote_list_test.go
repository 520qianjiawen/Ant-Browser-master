package backend

import (
	"ant-chrome/backend/internal/backup/channels"
	"context"
	"fmt"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
)

type stubRemoteListClient struct {
	id            channels.ID
	payloads      map[string]string
	downloadCalls atomic.Int32
}

func (s *stubRemoteListClient) ID() channels.ID                  { return s.id }
func (s *stubRemoteListClient) Test(context.Context) error       { return nil }
func (s *stubRemoteListClient) List(context.Context) ([]channels.File, error) { return nil, nil }
func (s *stubRemoteListClient) Upload(context.Context, string, string) (channels.File, error) {
	return channels.File{}, nil
}
func (s *stubRemoteListClient) UploadMetadata(context.Context, string, string) (channels.File, error) {
	return channels.File{}, nil
}
func (s *stubRemoteListClient) Download(_ context.Context, remoteName, localDestPath string) error {
	s.downloadCalls.Add(1)
	content, ok := s.payloads[remoteName]
	if !ok {
		return fmt.Errorf("not found: %s", remoteName)
	}
	return os.WriteFile(localDestPath, []byte(content), 0o644)
}

func TestBackupBuildRemoteHistoryEntriesFiltersJSONResolvesMetadataAndCaches(t *testing.T) {
	app := NewApp(t.TempDir())
	client := &stubRemoteListClient{
		id: channels.GDrive,
		payloads: map[string]string{
			"ant-chrome-proxies-extensions-20261202-163629.133639000.json": `{
  "format": "ant-chrome-backup-metadata",
  "version": 1,
  "packageType": "proxies_extensions"
}`,
			"ant-chrome-profile-backup-single--Test--20261024-100434.json": `{
  "format": "ant-chrome-backup-metadata",
  "version": 1,
  "packageType": "profile",
  "profileCount": 1,
  "profileNames": ["Test"]
}`,
		},
	}

	items := []channels.File{
		{Name: "ant-chrome-proxies-extensions-20261202-163629.133639000.json", Size: 612, ModifiedAt: "2026-12-02T08:36:30Z"},
		{Name: "ant-chrome-proxies-extensions-20261202-163629.133639000.zip", Size: 4200000, ModifiedAt: "2026-12-02T08:36:29Z"},
		{Name: "ant-chrome-profile-backup-single--Test--20261024-100434.json", Size: 507, ModifiedAt: "2026-10-24T02:04:35Z"},
		{Name: "ant-chrome-profile-backup-single--Test--20261024-100434.zip", Size: 2048000, ModifiedAt: "2026-10-24T02:04:34Z"},
		{Name: "ant-chrome-backup-20261105-095223.zip", Size: 9200000, ModifiedAt: "2026-11-05T02:08:26Z"},
	}

	entries := app.backupBuildRemoteHistoryEntries(context.Background(), client, "gdrive", items, true)
	if len(entries) != 3 {
		t.Fatalf("len(entries) = %d, want 3 (.json rows must be filtered out)", len(entries))
	}
	if calls := client.downloadCalls.Load(); calls != 2 {
		t.Fatalf("downloadCalls = %d, want 2 (skip missing companion when requireCompanion=true)", calls)
	}

	if entries[0]["name"] != "ant-chrome-proxies-extensions-20261202-163629.133639000.zip" ||
		entries[0]["size"] != int64(4200000) ||
		entries[0]["packageType"] != "proxies_extensions" ||
		entries[0]["metadataAvailable"] != true {
		t.Fatalf("unexpected entry[0]: %#v", entries[0])
	}

	if entries[1]["packageType"] != "profile" ||
		entries[1]["profileCount"] != 1 ||
		!reflect.DeepEqual(entries[1]["profileNames"], []string{"Test"}) ||
		entries[1]["metadataAvailable"] != true {
		t.Fatalf("unexpected entry[1]: %#v", entries[1])
	}

	if entries[2]["packageType"] != "full" || entries[2]["metadataAvailable"] != false {
		t.Fatalf("unexpected fallback entry[2]: %#v", entries[2])
	}

	// Second call should hit cache without any remote metadata downloads
	_ = app.backupBuildRemoteHistoryEntries(context.Background(), client, "gdrive", items, true)
	if calls := client.downloadCalls.Load(); calls != 2 {
		t.Fatalf("expected cache hit on second call, downloadCalls = %d, want 2", calls)
	}
}
