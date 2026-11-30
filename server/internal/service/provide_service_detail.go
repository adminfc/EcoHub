package service

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"server/internal/config"
	"server/internal/infra/db"
	"server/internal/model"
	filmsnapshot "server/internal/repository/film/snapshot"

	"github.com/redis/go-redis/v9"
)

const maxProvideVodDetailBatch = 100

// MaxProvideVodDetailBatch 单次详情查询最多返回的影片数；videolist/detail 分页的 limit 不得超过它，
// 否则客户端按 limit 计算页数会跳过超出部分的影片
const MaxProvideVodDetailBatch = maxProvideVodDetailBatch

// GetVodDetail 获取视频详情（带播放列表）
func (p *ProvideService) GetVodDetail(ids []string) []model.FilmDetail {
	if len(ids) == 0 {
		return []model.FilmDetail{}
	}

	mids := make([]int64, 0, len(ids))
	for _, idStr := range ids {
		idInt, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
		if err != nil || idInt <= 0 {
			continue
		}
		mids = append(mids, idInt)
	}
	if len(mids) == 0 {
		return []model.FilmDetail{}
	}
	if len(mids) > maxProvideVodDetailBatch {
		mids = mids[:maxProvideVodDetailBatch]
	}

	version := filmsnapshot.GetActiveReadModelVersion()
	snapshots := filmsnapshot.GetProjectedSnapshotsByMidsOrdered(version, mids)
	if len(snapshots) == 0 {
		return []model.FilmDetail{}
	}

	cachedVos := make(map[int64]*model.MovieDetailVo, len(snapshots))
	if db.Rdb != nil {
		pipe := db.Rdb.Pipeline()
		cmds := make(map[int64]*redis.StringCmd, len(snapshots))
		seenPiped := make(map[int64]struct{}, len(snapshots))
		for _, s := range snapshots {
			if _, ok := seenPiped[s.Mid]; ok {
				continue
			}
			seenPiped[s.Mid] = struct{}{}
			cmds[s.Mid] = pipe.Get(db.Cxt, fmt.Sprintf("%s:%d", config.FilmPlayInfoKey, s.Mid))
		}
		_, _ = pipe.Exec(db.Cxt)

		for mid, cmd := range cmds {
			val, err := cmd.Result()
			if err == nil && val != "" {
				if val == "{}" {
					cachedVos[mid] = &model.MovieDetailVo{}
				} else {
					var vo model.MovieDetailVo
					if json.Unmarshal([]byte(val), &vo) == nil {
						cachedVos[mid] = &vo
					}
				}
			}
		}
	}

	// 缓存未命中的影片并发加载（逐部串行加载时，一页 20 部冷数据约需 1 秒）
	vos := make([]*model.MovieDetailVo, len(snapshots))
	var wg sync.WaitGroup
	sem := make(chan struct{}, provideDetailLoadConcurrency)
	for i, s := range snapshots {
		if voPtr, ok := cachedVos[s.Mid]; ok && voPtr != nil {
			vos[i] = voPtr
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, mid int64) {
			defer wg.Done()
			defer func() { <-sem }()
			if fetched, err := IndexSvc.GetFilmDetail(int(mid)); err == nil {
				vos[i] = &fetched
			}
		}(i, s.Mid)
	}
	wg.Wait()

	detailList := make([]model.FilmDetail, 0, len(snapshots))
	for i, s := range snapshots {
		vo := vos[i]
		if vo == nil || (vo.Id == 0 && vo.Name == "") {
			continue
		}
		detailList = append(detailList, formatProvideFilmDetail(s, *vo))
	}

	return detailList
}

// provideDetailLoadConcurrency 批量详情并发加载上限，避免占满数据库连接池
const provideDetailLoadConcurrency = 8

func formatProvideFilmDetail(snapshot model.FilmListSnapshot, movieDetailVo model.MovieDetailVo) model.FilmDetail {
	typeID, typeName := resolveProvideTypeFromSnapshot(snapshot)

	var playFromList []string
	var playUrlList []string

	for _, source := range movieDetailVo.List {
		playFromList = append(playFromList, source.Name)

		var linkStrs []string
		for _, link := range source.LinkList {
			playLink := link.Link
			linkStrs = append(linkStrs, fmt.Sprintf("%s$%s", link.Episode, strings.ReplaceAll(playLink, "$", "")))
		}
		playUrlList = append(playUrlList, strings.Join(linkStrs, "#"))
	}

	vodPic := movieDetailVo.Picture
	if vodPic == "" {
		vodPic = snapshot.DisplayPicture()
	}

	vodYear := movieDetailVo.Year
	if vodYear == "" && snapshot.Year > 0 {
		vodYear = strconv.FormatInt(snapshot.Year, 10)
	}

	vodRemarks := snapshot.Remarks
	if vodRemarks == "" {
		vodRemarks = movieDetailVo.Remarks
	}

	return model.FilmDetail{
		VodID:       snapshot.Mid,
		TypeID:      typeID,
		TypeID1:     resolveProvideCurrentRootCategoryIDFromSnapshot(snapshot),
		TypeName:    typeName,
		VodName:     snapshot.Name,
		VodEn:       snapshot.Initial,
		VodTime:     resolveProvideSnapshotVodTime(snapshot),
		VodRemarks:  vodRemarks,
		VodPlayFrom: strings.Join(playFromList, "$$$"),
		VodPlayURL:  strings.Join(playUrlList, "$$$"),
		VodPic:      vodPic,
		VodSub:      movieDetailVo.SubTitle,
		VodClass:    movieDetailVo.ClassTag,
		VodActor:    movieDetailVo.Actor,
		VodDirector: movieDetailVo.Director,
		VodWriter:   movieDetailVo.Writer,
		VodBlurb:    movieDetailVo.Blurb,
		VodPubDate:  movieDetailVo.ReleaseDate,
		VodArea:     movieDetailVo.Area,
		VodLang:     movieDetailVo.Language,
		VodYear:     vodYear,
		VodState:    movieDetailVo.State,
		VodHits:     snapshot.Hits,
		VodScore:    movieDetailVo.DbScore,
		VodContent:  movieDetailVo.Content,
	}
}
