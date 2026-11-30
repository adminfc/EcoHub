package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"server/internal/config"
	"server/internal/infra/db"
	"server/internal/model"
	"server/internal/model/dto"
	"server/internal/repository"
	"server/internal/service"

	"github.com/gin-gonic/gin"
)

type ProvideHandler struct{}

var ProvideHd = new(ProvideHandler)

func resolveProvideBaseURL(c *gin.Context) (string, error) {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if forwardedProto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); forwardedProto != "" {
		scheme = forwardedProto
	}

	host := strings.TrimSpace(c.GetHeader("X-Forwarded-Host"))
	if host != "" {
		host = strings.TrimSpace(strings.Split(host, ",")[0])
	}
	if host == "" {
		host = strings.TrimSpace(c.Request.Host)
	}
	if host != "" {
		return scheme + "://" + host, nil
	}

	return "", errors.New("无法解析当前请求域名，请检查反向代理 Host/X-Forwarded-Host 配置")
}

func normalizeMediaURL(raw, baseURL string) string {
	if raw == "" || baseURL == "" {
		return raw
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		if strings.HasPrefix(baseURL, "https://") {
			return "https:" + raw
		}
		return "http:" + raw
	}
	if strings.HasPrefix(raw, "/") {
		return baseURL + raw
	}
	return baseURL + "/" + raw
}

func (h *ProvideHandler) HandleProvide(c *gin.Context) {
	ac := c.Query("ac")
	t, _ := strconv.Atoi(c.DefaultQuery("t", "0"))
	// 通用分页参数提取
	paging := dto.GetPageParams(c)
	pg := paging.Current
	limit := paging.PageSize

	wd := c.Query("wd")
	h_param, _ := strconv.Atoi(c.DefaultQuery("h", "0"))
	ids := c.Query("ids")
	sourceId := c.Query("source")

	tid, err := strconv.Atoi(c.Query("tid"))
	if err == nil && tid > 0 {
		t = tid
	}
	cid, _ := strconv.ParseInt(c.Query("cid"), 10, 64)

	year := c.Query("year")
	area := c.Query("area")
	lang := c.Query("language")
	if lang == "" {
		lang = c.Query("lang")
	}
	plot := c.Query("plot")
	sort := c.Query("sort")

	// 选中采集站时，优先直连该采集站返回原始数据
	if sourceId != "" {
		directYear, _ := strconv.Atoi(year)
		raw, err := service.ProvideSvc.GetVodDirectBySource(sourceId, ac, t, pg, wd, h_param, ids, directYear, area, lang, plot, sort)
		if err != nil {
			c.JSON(200, gin.H{"code": 0, "msg": "采集站直连失败: " + err.Error()})
			return
		}
		c.Data(200, "application/json; charset=utf-8", raw)
		return
	}

	classList, filters := service.ProvideSvc.GetClassList()
	if classList == nil {
		classList = []model.FilmClass{}
	}
	if t <= 0 && wd == "" && ids == "" && len(classList) > 0 {
		t = int(classList[0].ID)
	}

	baseURL, _ := resolveProvideBaseURL(c)

	normalizeVodListPic := func(list []model.FilmList) []model.FilmList {
		if len(list) == 0 {
			return list
		}
		cloned := make([]model.FilmList, len(list))
		copy(cloned, list)
		if baseURL == "" {
			return cloned
		}
		for i := range cloned {
			cloned[i].VodPic = normalizeMediaURL(cloned[i].VodPic, baseURL)
		}
		return cloned
	}

	normalizeDetailListPic := func(list []model.FilmDetail) []model.FilmDetail {
		if len(list) == 0 {
			return list
		}
		cloned := make([]model.FilmDetail, len(list))
		copy(cloned, list)
		if baseURL == "" {
			return cloned
		}
		for i := range cloned {
			cloned[i].VodPic = normalizeMediaURL(cloned[i].VodPic, baseURL)
		}
		return cloned
	}

	switch ac {
	case "list":
		page, pagecount, total, vodList, err := service.ProvideSvc.GetVodList(t, cid, pg, wd, h_param, year, area, lang, plot, sort, limit)
		if err != nil {
			c.JSON(200, gin.H{"code": 0, "msg": err.Error()})
			return
		}
		if vodList == nil {
			vodList = []model.FilmList{}
		}
		c.JSON(200, gin.H{
			"code":        1,
			"msg":         "数据列表",
			"page":        page,
			"pagecount":   pagecount,
			"limit":       limit,
			"total":       total,
			"recordcount": total,
			"list":        normalizeVodListPic(vodList),
			"class":       classList,
			"filters":     filters,
		})
	case "videolist", "detail":
		var idsArr []string
		if ids != "" {
			idsArr = strings.Split(ids, ",")
			vodList := service.ProvideSvc.GetVodDetail(idsArr)
			if vodList == nil {
				vodList = []model.FilmDetail{}
			}
			c.JSON(200, gin.H{
				"code":      1,
				"msg":       "数据列表",
				"page":      1,
				"pagecount": 1,
				"limit":     "20",
				"total":     len(vodList),
				"list":      normalizeDetailListPic(vodList),
				"class":     classList,
				"filters":   filters,
			})
		} else {
			// 详情列表每页最多只能取回 MaxProvideVodDetailBatch 部影片，limit 超过时会漏片
			if limit > service.MaxProvideVodDetailBatch {
				limit = service.MaxProvideVodDetailBatch
			}
			page, pagecount, total, vodListSimple, err := service.ProvideSvc.GetVodList(t, cid, pg, wd, h_param, year, area, lang, plot, sort, limit)
			if err != nil {
				c.JSON(200, gin.H{"code": 0, "msg": err.Error()})
				return
			}
			var _idsArr []string
			for _, v := range vodListSimple {
				_idsArr = append(_idsArr, strconv.FormatInt(v.VodID, 10))
			}
			detailList := service.ProvideSvc.GetVodDetail(_idsArr)
			if detailList == nil {
				detailList = []model.FilmDetail{}
			}
			c.JSON(200, gin.H{
				"code":        1,
				"msg":         "数据列表",
				"page":        page,
				"pagecount":   pagecount,
				"limit":       limit,
				"total":       total,
				"recordcount": total,
				"list":        normalizeDetailListPic(detailList),
				"class":       classList,
				"filters":     filters,
			})
		}

	default:
		page, pagecount, total, vodList, err := service.ProvideSvc.GetVodList(t, cid, pg, wd, h_param, year, area, lang, plot, sort, limit)
		if err != nil {
			c.JSON(200, gin.H{"code": 0, "msg": err.Error()})
			return
		}
		if vodList == nil {
			vodList = []model.FilmList{}
		}
		c.JSON(200, gin.H{
			"code":        1,
			"msg":         "数据列表",
			"page":        page,
			"pagecount":   pagecount,
			"limit":       limit,
			"total":       total,
			"recordcount": total,
			"list":        normalizeVodListPic(vodList),
			"class":       classList,
			"filters":     filters,
		})
	}
}

// resolveProvideAssetURL 将以 / 开头的站内路径（如 /upload/xxx.png）补全为当前访问域名下的绝对地址
func resolveProvideAssetURL(baseURL, raw string) string {
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return baseURL + raw
	}
	return raw
}

// HandleProvideConfig 提供给 TVBox/影视仓 的一键网络配置 (config.json)。
// 对应路由：
//   - GET /api/provide/tvbox (推荐：语义明确的标准端点)
//   - GET /api/provide/config (Deprecated: 早期路径别名，后续主版本计划移除)
//
// 注意：EcoHub 官方原生客户端（OHOS / Android）请走专属软件源端点 HandleProvideApp (/api/provide/app)。
func (h *ProvideHandler) HandleProvideConfig(c *gin.Context) {
	baseURL, err := resolveProvideBaseURL(c)
	if err != nil {
		c.JSON(500, gin.H{"code": 0, "msg": err.Error()})
		return
	}
	key := strings.TrimSpace(c.Query("key"))
	cacheKey := config.TVBoxNetworkConfigCacheKey + ":" + url.QueryEscape(baseURL)
	if key != "" {
		cacheKey += ":" + url.QueryEscape(key)
	}
	if db.Rdb != nil {
		if data, err := db.Rdb.Get(db.Cxt, cacheKey).Result(); err == nil && data != "" {
			var cached gin.H
			if json.Unmarshal([]byte(data), &cached) == nil {
				c.JSON(200, cached)
				return
			}
		}
	}

	apiPath := baseURL + "/api/provide/vod"
	baseVodApi := apiPath
	if key != "" {
		baseVodApi = apiPath + "?key=" + url.QueryEscape(key)
	}

	tvbox := repository.GetSiteBasic().TVBox
	sites := []gin.H{
		{
			"key":         "EcoHub",
			"name":        tvbox.SiteName,
			"type":        1,
			"api":         baseVodApi,
			"searchable":  1,
			"quickSearch": 1,
			"filterable":  1,
		},
	}

	for _, source := range repository.GetCollectSourceList() {
		if tvbox.HideSources {
			break
		}
		if !source.State {
			continue
		}
		sourceApi := apiPath + "?source=" + url.QueryEscape(source.Id)
		if key != "" {
			sourceApi += "&key=" + url.QueryEscape(key)
		}
		sites = append(sites, gin.H{
			"key":         "source_" + source.Id,
			"name":        tvbox.FormatSourceName(source.Name),
			"type":        1,
			"api":         sourceApi,
			"searchable":  1,
			"quickSearch": 1,
			"filterable":  1,
		})
	}

	configJson := gin.H{
		"spider":    resolveProvideAssetURL(baseURL, tvbox.Spider),
		"wallpaper": resolveProvideAssetURL(baseURL, tvbox.Wallpaper),
		"logo":      resolveProvideAssetURL(baseURL, tvbox.Logo),
		"sites":     sites,
	}
	if lives := buildProvideLives(baseURL, key, repository.GetTVBoxLiveConfig()); len(lives) > 0 {
		configJson["lives"] = lives
	}
	if db.Rdb != nil {
		if data, err := json.Marshal(configJson); err == nil {
			db.Rdb.Set(db.Cxt, cacheKey, string(data), time.Minute*30)
		}
	}

	c.JSON(200, configJson)
}

// buildProvideLives 生成 TVBox config.json 的 lives[]（type=0：TXT / M3U 直播源）
func buildProvideLives(baseURL, key string, live model.TVBoxLiveConfig) []gin.H {
	lives := make([]gin.H, 0, len(live.Lives)+1)
	appendLive := func(name, liveURL, epg, logo, ua string) {
		item := gin.H{"name": name, "type": 0, "url": liveURL}
		if epg != "" {
			item["epg"] = resolveProvideAssetURL(baseURL, epg)
		}
		if logo != "" {
			item["logo"] = resolveProvideAssetURL(baseURL, logo)
		}
		if ua != "" {
			item["ua"] = ua
		}
		lives = append(lives, item)
	}

	if live.HasCustomChannels() {
		customURL := baseURL + "/api/provide/tvbox/live"
		if key != "" {
			customURL += "?key=" + url.QueryEscape(key)
		}
		c := live.Custom
		appendLive(c.Name, customURL, c.EPG, c.Logo, c.UA)
	}
	for _, l := range live.Lives {
		if !l.Enabled {
			continue
		}
		appendLive(l.Name, resolveProvideAssetURL(baseURL, l.URL), l.EPG, l.Logo, l.UA)
	}
	return lives
}

// HandleProvideLiveChannels 输出后台维护的自定义直播频道列表（TXT / M3U 原文）
// 对应路由：GET /api/provide/tvbox/live（与 /tvbox 共用订阅密钥校验）
func (h *ProvideHandler) HandleProvideLiveChannels(c *gin.Context) {
	live := repository.GetTVBoxLiveConfig()
	if !live.HasCustomChannels() {
		c.String(http.StatusNotFound, "未配置自定义直播频道")
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(live.Custom.Content+"\n"))
}

// HandleProvideApp 提供给 EcoHub 官方原生客户端（OHOS / Android）的软件源描述配置
func (h *ProvideHandler) HandleProvideApp(c *gin.Context) {
	baseURL, err := resolveProvideBaseURL(c)
	if err != nil {
		c.JSON(500, gin.H{"code": 0, "msg": err.Error()})
		return
	}
	basic := repository.GetSiteBasic()
	siteName := strings.TrimSpace(basic.SiteName)
	if siteName == "" {
		siteName = "EcoHub"
	}

	c.JSON(200, gin.H{
		"code": 1,
		"msg":  "EcoHub 客户端软件源在线",
		"data": gin.H{
			"site_name":      siteName,
			"site_url":       baseURL,
			"api_base":       baseURL + "/api",
			"version":        config.Version,
			"private_access": basic.PrivateAccess,
			"status":         "online",
		},
	})
}
