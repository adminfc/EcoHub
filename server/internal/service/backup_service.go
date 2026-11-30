package service

import (
	"errors"
	"fmt"
	"time"

	"server/internal/config"
	"server/internal/model"
	"server/internal/notify"
	"server/internal/repository"
	filmrepo "server/internal/repository/film"
	"server/internal/spider"
)

// BackupService 站点配置备份/恢复（不含影视库存与账号）
type BackupService struct{}

var BackupSvc = new(BackupService)

// ExportConfig 导出当前可迁移配置
func (s *BackupService) ExportConfig() model.ConfigBackup {
	sources := repository.GetCollectSourceList()
	if sources == nil {
		sources = []model.FilmSource{}
	}
	tasks := repository.GetAllFilmTask()
	if tasks == nil {
		tasks = []model.FilmCollectTask{}
	}
	banners := repository.GetBanners()
	if banners == nil {
		banners = model.Banners{}
	}

	site := repository.GetSiteBasic()
	tvboxLive := repository.GetTVBoxLiveConfig()
	notifyCfg := repository.GetNotifyConfig()

	rules, _ := repository.ListAllMappingRules(repository.MappingRuleQuery{})
	exports := make([]model.MappingRuleExport, 0, len(rules))
	for _, r := range rules {
		exports = append(exports, model.MappingRuleExport{
			Group:     r.Group,
			Raw:       r.Raw,
			Target:    r.Target,
			MatchType: r.MatchType,
			Remarks:   r.Remarks,
		})
	}

	return model.ConfigBackup{
		Version:      model.ConfigBackupVersion,
		ExportedAt:   time.Now().Format(time.RFC3339),
		AppVersion:   config.Version,
		Site:         &site,
		TVBoxLive:    &tvboxLive,
		FilmSources:  sources,
		CronTasks:    tasks,
		Banners:      banners,
		Notify:       &notifyCfg,
		MappingRules: exports,
	}
}

// ImportConfig 按模块恢复配置备份（调用方已校验密码）
func (s *BackupService) ImportConfig(req model.ConfigBackupImportRequest) error {
	if !req.Modules.Any() {
		return errors.New("请至少选择一个要导入的模块")
	}
	backup := req.Backup
	if backup.Version != 0 && backup.Version != model.ConfigBackupVersion {
		return fmt.Errorf("不支持的备份版本：%d（当前支持 %d）", backup.Version, model.ConfigBackupVersion)
	}

	// 导入采集站会替换主站并清空主站数据；停止采集只发出取消信号、不会等待写库结束，因此要求先手动停止
	if (req.Modules.FilmSources || req.Modules.CronTasks) && spider.IsAnyTaskRunning() {
		return errors.New("当前有采集任务正在运行，请先停止所有任务后再导入采集站或定时任务")
	}

	if req.Modules.Site {
		if backup.Site == nil {
			return errors.New("备份中缺少网站配置数据")
		}
		if err := repository.SaveSiteBasic(*backup.Site); err != nil {
			return fmt.Errorf("导入网站配置失败: %w", err)
		}
		// 旧版备份没有直播配置，此时保留当前配置
		if backup.TVBoxLive != nil {
			if err := repository.SaveTVBoxLiveConfig(*backup.TVBoxLive); err != nil {
				return fmt.Errorf("导入 TVBox 直播配置失败: %w", err)
			}
		}
		clearProvideNetworkConfigCache()
	}

	if req.Modules.FilmSources {
		list := backup.FilmSources
		if list == nil {
			list = []model.FilmSource{}
		}
		// 导入前清理旧站限流器
		oldSources := repository.GetCollectSourceList()
		for _, src := range oldSources {
			spider.ClearLimiter(src.Id)
		}
		if err := repository.ReplaceCollectSources(list); err != nil {
			return fmt.Errorf("导入采集站失败: %w", err)
		}
		for _, src := range list {
			spider.ClearLimiter(src.Id)
		}
		if err := s.afterSourcesReplaced(oldSources, repository.GetCollectSourceList()); err != nil {
			return err
		}
		clearProvideNetworkConfigCache()
	}

	if req.Modules.CronTasks {
		tasks := backup.CronTasks
		if tasks == nil {
			tasks = []model.FilmCollectTask{}
		}
		// 先卸掉旧任务运行时
		for _, t := range repository.GetAllFilmTask() {
			spider.RemoveCronByTaskId(t.Id)
		}
		if err := repository.ResetFilmTasks(tasks); err != nil {
			return fmt.Errorf("导入定时任务失败: %w", err)
		}
		for _, t := range repository.GetAllFilmTask() {
			if err := spider.ReloadCronTask(t.Id); err != nil {
				// 单任务重载失败不阻断整批导入
				_ = err
			}
		}
	}

	if req.Modules.Banners {
		banners := backup.Banners
		if banners == nil {
			banners = model.Banners{}
		}
		if err := repository.SaveBanners(banners); err != nil {
			return fmt.Errorf("导入首页轮播失败: %w", err)
		}
	}

	if req.Modules.Notify {
		if backup.Notify == nil {
			return errors.New("备份中缺少通知配置数据")
		}
		if err := notify.SaveConfig(*backup.Notify); err != nil {
			return fmt.Errorf("导入通知配置失败: %w", err)
		}
	}

	if req.Modules.MappingRules {
		exports := backup.MappingRules
		if exports == nil {
			exports = []model.MappingRuleExport{}
		}
		if err := repository.ReplaceMappingRules(exports); err != nil {
			return fmt.Errorf("导入映射规则失败: %w", err)
		}
	}

	return nil
}

// afterSourcesReplaced 导入采集站后的收尾：主站变化时走与「切换主站」相同的数据重置，
// 并在后台清理被移除采集站与新主站遗留的附属数据。
func (s *BackupService) afterSourcesReplaced(oldSources, newSources []model.FilmSource) error {
	oldMaster, newMaster := "", ""
	oldIDs := make(map[string]struct{}, len(oldSources))
	for _, src := range oldSources {
		oldIDs[src.Id] = struct{}{}
		if src.Grade == model.MasterCollect {
			oldMaster = src.Id
		}
	}
	newIDs := make(map[string]struct{}, len(newSources))
	for _, src := range newSources {
		newIDs[src.Id] = struct{}{}
		if src.Grade == model.MasterCollect {
			newMaster = src.Id
		}
	}

	// 被移除采集站的数据在函数结束（主站重置完成）后再后台清理，避免与重置并发写库
	defer func() {
		for id := range oldIDs {
			if _, kept := newIDs[id]; !kept {
				repository.PurgeDeletedSourceDataAsync(id)
			}
		}
	}()

	if oldMaster == newMaster {
		return nil
	}
	affected := make([]string, 0, 2)
	for _, id := range []string{oldMaster, newMaster} {
		if id != "" {
			affected = append(affected, id)
		}
	}
	if err := filmrepo.ClearMasterDataBySourceIDsFast(affected...); err != nil {
		return fmt.Errorf("导入后主站切换数据清理失败: %w", err)
	}
	if newMaster == "" {
		return nil
	}
	repository.PurgeOwnSlavePlaylistsAsync(newMaster)
	if err := SpiderSvc.SyncMasterCategoryTree(); err != nil {
		return fmt.Errorf("导入后同步主站分类树失败: %w", err)
	}
	return nil
}
