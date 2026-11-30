package repository

import (
	"fmt"
	"testing"

	"server/internal/infra/db"
	"server/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupSlavePlaylistPurgeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := gdb.AutoMigrate(&model.FilmSource{}, &model.SlaveMoviePlaylist{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	orig := db.Mdb
	db.Mdb = gdb
	t.Cleanup(func() { db.Mdb = orig })
	return gdb
}

func seedSlavePlaylists(t *testing.T, gdb *gorm.DB, sourceID string, n int) {
	t.Helper()
	rows := make([]model.SlaveMoviePlaylist, n)
	for i := range rows {
		rows[i] = model.SlaveMoviePlaylist{SourceId: sourceID, MovieKey: fmt.Sprintf("k%d", i), Content: "[]"}
	}
	if err := gdb.CreateInBatches(rows, 500).Error; err != nil {
		t.Fatalf("seed playlists: %v", err)
	}
}

func countSlavePlaylists(gdb *gorm.DB, sourceID string) int64 {
	var n int64
	gdb.Unscoped().Model(&model.SlaveMoviePlaylist{}).Where("source_id = ?", sourceID).Count(&n)
	return n
}

func TestPurgeOwnSlavePlaylists_DeletesInBatches(t *testing.T) {
	gdb := setupSlavePlaylistPurgeTestDB(t)
	gdb.Create(&model.FilmSource{Id: "m", Name: "主站", Uri: "https://m.test", Grade: model.MasterCollect})
	seedSlavePlaylists(t, gdb, "m", slavePlaylistPurgeBatch*2+7)
	seedSlavePlaylists(t, gdb, "other", 3)

	PurgeOwnSlavePlaylistsAsync("m")
	WaitSlavePlaylistPurges()

	if n := countSlavePlaylists(gdb, "m"); n != 0 {
		t.Fatalf("expected master's own playlists purged, %d left", n)
	}
	if n := countSlavePlaylists(gdb, "other"); n != 3 {
		t.Fatalf("other source playlists must be kept, got %d", n)
	}
}

func TestPurgeOwnSlavePlaylists_StopsWhenNotMaster(t *testing.T) {
	gdb := setupSlavePlaylistPurgeTestDB(t)
	gdb.Create(&model.FilmSource{Id: "s", Name: "附属站", Uri: "https://s.test", Grade: model.SlaveCollect})
	seedSlavePlaylists(t, gdb, "s", 5)

	deleted, err := PurgeOwnSlavePlaylists("s")
	if err != nil || deleted != 0 || countSlavePlaylists(gdb, "s") != 5 {
		t.Fatalf("slave source playlists must not be purged: deleted=%d err=%v", deleted, err)
	}
}
