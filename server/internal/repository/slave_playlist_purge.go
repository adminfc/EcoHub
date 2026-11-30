package repository

import (
	"log"
	"strings"
	"sync"
	"time"

	"server/internal/infra/db"
	"server/internal/model"
)

// sourceDataPurgeBatch 每批删除的行数；附属播放列表每行含整段播放地址 JSON，批次过大易超过 MySQL readTimeout
const sourceDataPurgeBatch = 2000

// slavePlaylistPurgeBatch 兼容旧名称
const slavePlaylistPurgeBatch = sourceDataPurgeBatch

var (
	sourceDataPurging sync.Map // purgeKind:sourceID -> struct{}
	sourceDataPurgeWG sync.WaitGroup
)

// WaitSlavePlaylistPurges 等待后台采集站数据清理结束（测试与优雅退出使用）
func WaitSlavePlaylistPurges() {
	sourceDataPurgeWG.Wait()
}

// shouldPurgeFunc 每批删除前调用；返回 false 表示条件已不成立，应立即停止
type shouldPurgeFunc func(sourceID string) (bool, error)

func isMasterSource(sourceID string) (bool, error) {
	var n int64
	err := db.Mdb.Model(&model.FilmSource{}).Where("id = ? AND grade = ?", sourceID, model.MasterCollect).Count(&n).Error
	return n > 0, err
}

func isDeletedSource(sourceID string) (bool, error) {
	var n int64
	err := db.Mdb.Model(&model.FilmSource{}).Where("id = ?", sourceID).Count(&n).Error
	return n == 0, err
}

// PurgeOwnSlavePlaylistsAsync 附属站升级为主站后，在后台分批硬删除它作为附属站时留下的播放列表。
// 单个附属站常有十几到几十万行，放进请求事务会超过 MySQL readTimeout(30s) 与前端代理超时，导致切换主站失败回滚。
// 该站不再是主站时立即停止，避免误删重新降级后采集的数据。
func PurgeOwnSlavePlaylistsAsync(sourceID string) {
	startSourcePurge("master-own-playlists", sourceID, isMasterSource, []any{&model.SlaveMoviePlaylist{}})
}

// PurgeDeletedSourceDataAsync 采集站删除后，在后台分批硬删除它的附属播放列表与海报图源数据。
// 若同 ID 的采集站被重新添加，立即停止。
func PurgeDeletedSourceDataAsync(sourceID string) {
	startSourcePurge("deleted-source-data", sourceID, isDeletedSource, []any{&model.SlaveMoviePlaylist{}, &model.MoviePoster{}})
}

func startSourcePurge(kind, sourceID string, should shouldPurgeFunc, models []any) {
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" || db.Mdb == nil {
		return
	}
	key := kind + ":" + sourceID
	if _, running := sourceDataPurging.LoadOrStore(key, struct{}{}); running {
		return
	}
	sourceDataPurgeWG.Add(1)
	go func() {
		defer sourceDataPurgeWG.Done()
		defer sourceDataPurging.Delete(key)
		startedAt := time.Now()
		total, err := purgeSourceRows(sourceID, should, models)
		if err != nil {
			log.Printf("[Collect] 后台清理 %s %s 中断: deleted=%d cost=%s err=%v", kind, sourceID, total, time.Since(startedAt), err)
			return
		}
		if total > 0 {
			log.Printf("[Collect] 后台清理 %s %s 完成: deleted=%d cost=%s", kind, sourceID, total, time.Since(startedAt))
		}
	}()
}

// PurgeOwnSlavePlaylists 同步分批删除指定主站的附属播放列表（该站不再是主站时立即停止）
func PurgeOwnSlavePlaylists(sourceID string) (int64, error) {
	return purgeSourceRows(sourceID, isMasterSource, []any{&model.SlaveMoviePlaylist{}})
}

func purgeSourceRows(sourceID string, should shouldPurgeFunc, models []any) (int64, error) {
	var total int64
	for _, m := range models {
		for {
			ok, err := should(sourceID)
			if err != nil {
				return total, err
			}
			if !ok {
				return total, nil
			}
			var ids []uint
			if err := db.Mdb.Unscoped().Model(m).
				Where("source_id = ?", sourceID).
				Limit(sourceDataPurgeBatch).
				Pluck("id", &ids).Error; err != nil {
				return total, err
			}
			if len(ids) == 0 {
				break
			}
			res := db.Mdb.Unscoped().Where("id IN ?", ids).Delete(m)
			if res.Error != nil {
				return total, res.Error
			}
			total += res.RowsAffected
			if len(ids) < sourceDataPurgeBatch {
				break
			}
		}
	}
	return total, nil
}

// ResumeSourceDataPurges 启动时补扫：进程重启或清理中断后，继续清理
// 「属于当前主站的附属播放列表」与「已删除采集站的附属播放列表、海报」。
func ResumeSourceDataPurges() {
	if db.Mdb == nil {
		return
	}
	var sources []model.FilmSource
	if err := db.Mdb.Select("id", "grade").Find(&sources).Error; err != nil {
		log.Printf("[Collect] 启动补扫采集站数据失败: %v", err)
		return
	}
	existing := make(map[string]model.SourceGrade, len(sources))
	for _, s := range sources {
		existing[s.Id] = s.Grade
	}
	seen := map[string]bool{}
	for _, m := range []any{&model.SlaveMoviePlaylist{}, &model.MoviePoster{}} {
		var ids []string
		// source_id 是联合唯一索引的最左列，DISTINCT 可走索引
		if err := db.Mdb.Unscoped().Model(m).Distinct("source_id").Pluck("source_id", &ids).Error; err != nil {
			log.Printf("[Collect] 启动补扫采集站数据失败: %v", err)
			continue
		}
		for _, id := range ids {
			if id == "" || seen[id] {
				continue
			}
			grade, ok := existing[id]
			switch {
			case !ok:
				seen[id] = true
				PurgeDeletedSourceDataAsync(id)
			case grade == model.MasterCollect:
				if _, isPlaylist := m.(*model.SlaveMoviePlaylist); isPlaylist {
					seen[id] = true
					PurgeOwnSlavePlaylistsAsync(id)
				}
			}
		}
	}
}
