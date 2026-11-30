package repository

import (
	"log"
	"strings"
	"sync"
	"time"

	"server/internal/infra/db"
	"server/internal/model"
)

// slavePlaylistPurgeBatch 每批删除的附属播放列表行数；行内含整段播放地址 JSON，批次过大易超过 MySQL readTimeout
const slavePlaylistPurgeBatch = 2000

var (
	slavePlaylistPurging sync.Map // sourceID -> struct{}
	slavePlaylistPurgeWG sync.WaitGroup
)

// WaitSlavePlaylistPurges 等待后台附属播放列表清理结束（测试与优雅退出使用）
func WaitSlavePlaylistPurges() {
	slavePlaylistPurgeWG.Wait()
}

// PurgeOwnSlavePlaylistsAsync 附属站升级为主站后，在后台分批硬删除它作为附属站时留下的播放列表。
// 单个附属站常有十几到几十万行，放进请求事务会超过 MySQL readTimeout(30s) 与前端代理超时，导致切换主站失败回滚。
func PurgeOwnSlavePlaylistsAsync(sourceID string) {
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" || db.Mdb == nil {
		return
	}
	if _, running := slavePlaylistPurging.LoadOrStore(sourceID, struct{}{}); running {
		return
	}
	slavePlaylistPurgeWG.Add(1)
	go func() {
		defer slavePlaylistPurgeWG.Done()
		defer slavePlaylistPurging.Delete(sourceID)
		startedAt := time.Now()
		total, err := PurgeOwnSlavePlaylists(sourceID)
		if err != nil {
			log.Printf("[Collect] 清理主站 %s 历史附属播放列表中断: deleted=%d cost=%s err=%v", sourceID, total, time.Since(startedAt), err)
			return
		}
		log.Printf("[Collect] 清理主站 %s 历史附属播放列表完成: deleted=%d cost=%s", sourceID, total, time.Since(startedAt))
	}()
}

// PurgeOwnSlavePlaylists 同步分批删除指定主站的附属播放列表；该站不再是主站时立即停止，避免误删重新降级后采集的数据。
func PurgeOwnSlavePlaylists(sourceID string) (int64, error) {
	var total int64
	for {
		var masterCount int64
		if err := db.Mdb.Model(&model.FilmSource{}).
			Where("id = ? AND grade = ?", sourceID, model.MasterCollect).
			Count(&masterCount).Error; err != nil {
			return total, err
		}
		if masterCount == 0 {
			return total, nil
		}

		var ids []uint
		if err := db.Mdb.Unscoped().Model(&model.SlaveMoviePlaylist{}).
			Where("source_id = ?", sourceID).
			Limit(slavePlaylistPurgeBatch).
			Pluck("id", &ids).Error; err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		res := db.Mdb.Unscoped().Where("id IN ?", ids).Delete(&model.SlaveMoviePlaylist{})
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
		if len(ids) < slavePlaylistPurgeBatch {
			return total, nil
		}
	}
}
