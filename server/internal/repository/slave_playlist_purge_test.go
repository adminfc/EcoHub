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
	if err := gdb.AutoMigrate(&model.FilmSource{}, &model.SlaveMoviePlaylist{}, &model.MoviePoster{}); err != nil {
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

func countPosters(gdb *gorm.DB, sourceID string) int64 {
	var n int64
	gdb.Unscoped().Model(&model.MoviePoster{}).Where("source_id = ?", sourceID).Count(&n)
	return n
}

func TestPurgeDeletedSourceData(t *testing.T) {
	gdb := setupSlavePlaylistPurgeTestDB(t)
	gdb.Create(&model.FilmSource{Id: "kept", Name: "保留站", Uri: "https://kept.test", Grade: model.SlaveCollect})
	seedSlavePlaylists(t, gdb, "gone", slavePlaylistPurgeBatch+3)
	seedSlavePlaylists(t, gdb, "kept", 4)
	gdb.Create(&model.MoviePoster{SourceId: "gone", MovieKey: "k1"})
	gdb.Create(&model.MoviePoster{SourceId: "kept", MovieKey: "k1"})

	PurgeDeletedSourceDataAsync("gone")
	PurgeDeletedSourceDataAsync("kept") // 仍存在的站点不能被清理
	WaitSlavePlaylistPurges()

	if countSlavePlaylists(gdb, "gone") != 0 || countPosters(gdb, "gone") != 0 {
		t.Fatalf("deleted source data should be purged")
	}
	if countSlavePlaylists(gdb, "kept") != 4 || countPosters(gdb, "kept") != 1 {
		t.Fatalf("existing source data must be kept")
	}
}

func TestResumeSourceDataPurges(t *testing.T) {
	gdb := setupSlavePlaylistPurgeTestDB(t)
	gdb.Create(&model.FilmSource{Id: "m", Name: "主站", Uri: "https://m.test", Grade: model.MasterCollect})
	gdb.Create(&model.FilmSource{Id: "s", Name: "附属站", Uri: "https://s.test", Grade: model.SlaveCollect})
	seedSlavePlaylists(t, gdb, "m", 5)       // 主站遗留的附属数据
	seedSlavePlaylists(t, gdb, "s", 5)       // 正常附属数据
	seedSlavePlaylists(t, gdb, "deleted", 5) // 已删除站点的残留
	gdb.Create(&model.MoviePoster{SourceId: "deleted", MovieKey: "k1"})
	gdb.Create(&model.MoviePoster{SourceId: "m", MovieKey: "k1"}) // 主站海报不属于清理范围

	ResumeSourceDataPurges()
	WaitSlavePlaylistPurges()

	if countSlavePlaylists(gdb, "m") != 0 || countSlavePlaylists(gdb, "deleted") != 0 || countPosters(gdb, "deleted") != 0 {
		t.Fatalf("leftovers should be purged on resume")
	}
	if countSlavePlaylists(gdb, "s") != 5 || countPosters(gdb, "m") != 1 {
		t.Fatalf("valid data must be kept")
	}
}
