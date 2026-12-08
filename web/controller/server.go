package controller

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/disp911/space-ui/v3/logger"
	"github.com/disp911/space-ui/v3/web/global"
	"github.com/disp911/space-ui/v3/web/service"
	"github.com/disp911/space-ui/v3/web/websocket"

	"github.com/gin-gonic/gin"
)

var filenameRegex = regexp.MustCompile(`^[a-zA-Z0-9_\-.]+$`)

var unsafeFilenameChars = regexp.MustCompile(`[^a-zA-Z0-9_\-.]`)

// ServerController handles server management and status-related operations.
type ServerController struct {
	BaseController

	serverService  service.ServerService
	settingService service.SettingService
	panelService   service.PanelService
	telemtService  service.TelemtService

	lastStatus *service.Status

	lastVersions        []string
	lastGetVersionsTime int64 // unix seconds
}

// NewServerController creates a new ServerController, initializes routes, and starts background tasks.
func NewServerController(g *gin.RouterGroup) *ServerController {
	a := &ServerController{}
	a.initRouter(g)
	a.startTask()
	return a
}

// initRouter sets up the routes for server status, Xray management, and utility endpoints.
func (a *ServerController) initRouter(g *gin.RouterGroup) {

	g.GET("/status", a.status)
	g.GET("/cpuHistory/:bucket", a.getCpuHistoryBucket)
	g.GET("/getXrayVersion", a.getXrayVersion)
	g.GET("/getPanelUpdateInfo", a.getPanelUpdateInfo)
	g.GET("/updateState", a.updateState)
	g.GET("/getConfigJson", a.getConfigJson)
	g.GET("/getDb", a.getDb)
	g.GET("/importResult", a.importResult)
	g.GET("/getNewUUID", a.getNewUUID)
	g.GET("/getNewX25519Cert", a.getNewX25519Cert)
	g.GET("/getNewmldsa65", a.getNewmldsa65)
	g.GET("/getNewmlkem768", a.getNewmlkem768)
	g.GET("/getNewVlessEnc", a.getNewVlessEnc)

	g.POST("/stopXrayService", a.stopXrayService)
	g.POST("/restartXrayService", a.restartXrayService)
	g.POST("/stopTelemtService", a.stopTelemtService)
	g.POST("/restartTelemtService", a.restartTelemtService)
	g.POST("/installXray/:version", a.installXray)
	g.POST("/updatePanel", a.updatePanel)
	g.POST("/updateGeofile", a.updateGeofile)
	g.POST("/updateGeofile/:fileName", a.updateGeofile)
	g.POST("/logs/:count", a.getLogs)
	g.POST("/xraylogs", a.getXrayLogs)
	g.POST("/xraylogs/download", a.downloadXrayLogs)
	g.POST("/importDB", a.importDB)
	g.POST("/getNewEchCert", a.getNewEchCert)
}

// refreshStatus updates the cached server status and collects CPU history.
func (a *ServerController) refreshStatus() {
	a.lastStatus = a.serverService.GetStatus(a.lastStatus)
	// collect cpu history when status is fresh
	if a.lastStatus != nil {
		a.serverService.AppendCpuSample(time.Now(), a.lastStatus.Cpu)
		// Broadcast status update via WebSocket
		websocket.BroadcastStatus(a.lastStatus)
	}
}

// startTask initiates background tasks for continuous status monitoring.
func (a *ServerController) startTask() {
	webServer := global.GetWebServer()
	c := webServer.GetCron()
	c.AddFunc("@every 2s", func() {
		// Always refresh to keep CPU history collected continuously.
		// Sampling is lightweight and capped to ~6 hours in memory.
		a.refreshStatus()
	})
}

// status returns the current server status information.
func (a *ServerController) status(c *gin.Context) { jsonObj(c, a.lastStatus, nil) }

// getCpuHistoryBucket retrieves aggregated CPU usage history based on the specified time bucket.
func (a *ServerController) getCpuHistoryBucket(c *gin.Context) {
	bucketStr := c.Param("bucket")
	bucket, err := strconv.Atoi(bucketStr)
	if err != nil || bucket <= 0 {
		jsonMsg(c, "invalid bucket", fmt.Errorf("bad bucket"))
		return
	}
	// 60 buckets of this many seconds: the last 5 minutes, 30 minutes, 1 hour or 5 hours.
	allowed := map[int]bool{
		5:   true,
		30:  true,
		60:  true,
		300: true,
	}
	if !allowed[bucket] {
		jsonMsg(c, "invalid bucket", fmt.Errorf("unsupported bucket"))
		return
	}
	points := a.serverService.AggregateCpuHistory(bucket, 60)
	jsonObj(c, points, nil)
}

// getXrayVersion retrieves available Xray versions, with caching for 1 minute.
func (a *ServerController) getXrayVersion(c *gin.Context) {
	now := time.Now().Unix()
	if now-a.lastGetVersionsTime <= 60 { // 1 minute cache
		jsonObj(c, a.lastVersions, nil)
		return
	}

	versions, err := a.serverService.GetXrayVersions()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "getVersion"), err)
		return
	}

	a.lastVersions = versions
	a.lastGetVersionsTime = now

	jsonObj(c, versions, nil)
}

// getPanelUpdateInfo retrieves the current and latest panel version.
func (a *ServerController) getPanelUpdateInfo(c *gin.Context) {
	info, err := a.panelService.GetUpdateInfo()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.panelUpdateCheckPopover"), err)
		return
	}
	jsonObj(c, info, nil)
}

// installXray installs or updates Xray to the specified version.
func (a *ServerController) installXray(c *gin.Context) {
	version := c.Param("version")
	zipFileName, err := a.serverService.DownloadXray(version)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.xraySwitchVersionPopover"), err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.index.xraySwitchVersionPopover"), nil)
	afterAnswer(func() {
		if err := a.serverService.InstallXray(zipFileName); err != nil {
			websocket.BroadcastXrayState("error", err.Error())
		}
	})
}

// afterAnswer runs f a moment after the answer has gone out. Behind REALITY
// the panel is reached through Xray, so stopping Xray drops the very
// request that asked for it: such requests are answered first, in either
// mode alike, and a failure after the answer shows in Xray's state.
func afterAnswer(f func()) {
	go func() {
		time.Sleep(time.Second)
		f()
	}()
}

// updateState reports the panel's version and the outcome of the last update.
func (a *ServerController) updateState(c *gin.Context) {
	jsonObj(c, a.panelService.GetUpdateState(), nil)
}

// updatePanel starts a panel self-update to the latest release.
func (a *ServerController) updatePanel(c *gin.Context) {
	err := a.panelService.StartUpdate()
	jsonMsg(c, I18nWeb(c, "pages.index.panelUpdateStartedPopover"), err)
}

// updateGeofile updates the specified geo file for Xray.
func (a *ServerController) updateGeofile(c *gin.Context) {
	fileName := c.Param("fileName")

	// Validate the filename for security (prevent path traversal attacks)
	if fileName != "" && !a.serverService.IsValidGeofileName(fileName) {
		jsonMsg(c, I18nWeb(c, "pages.index.geofileUpdatePopover"),
			fmt.Errorf("invalid filename: contains unsafe characters or path traversal patterns"))
		return
	}

	err := a.serverService.UpdateGeofile(fileName)
	jsonMsg(c, I18nWeb(c, "pages.index.geofileUpdatePopover"), err)
}

// stopXrayService stops the Xray service.
func (a *ServerController) stopXrayService(c *gin.Context) {
	err := a.serverService.StopXrayService()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.xray.stopError"), err)
		websocket.BroadcastXrayState("error", err.Error())
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.xray.stopSuccess"), err)
	websocket.BroadcastXrayState("stop", "")
	websocket.BroadcastNotification(
		I18nWeb(c, "pages.xray.stopSuccess"),
		"Xray service has been stopped",
		"warning",
	)
}

// restartXrayService restarts the Xray service.
func (a *ServerController) restartXrayService(c *gin.Context) {
	jsonMsg(c, I18nWeb(c, "pages.xray.restartSuccess"), nil)
	afterAnswer(func() {
		if err := a.serverService.RestartXrayService(); err != nil {
			websocket.BroadcastXrayState("error", err.Error())
			return
		}
		websocket.BroadcastXrayState("running", "")
	})
}

// stopTelemtService stops the Telegram proxy until it is restarted.
func (a *ServerController) stopTelemtService(c *gin.Context) {
	if err := a.telemtService.StopTelemt(); err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.telemtStopError"), err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.index.telemtStopSuccess"), nil)
}

// restartTelemtService restarts the Telegram proxy, also after a stop.
func (a *ServerController) restartTelemtService(c *gin.Context) {
	if err := a.telemtService.RestartTelemt(); err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.telemtRestartError"), err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.index.telemtRestartSuccess"), nil)
}

// getLogs retrieves the application logs based on count, level, and syslog filters.
func (a *ServerController) getLogs(c *gin.Context) {
	count := c.Param("count")
	level := c.PostForm("level")
	syslog := c.PostForm("syslog")
	logs := a.serverService.GetLogs(count, level, syslog)
	jsonObj(c, logs, nil)
}

// getXrayLogs retrieves one page of Xray logs for a single day of the panel's
// time zone, with filtering options for client, direct, blocked, and proxy
// traffic.
func (a *ServerController) getXrayLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.PostForm("page"))
	freedoms, blackholes := a.xrayOutboundTags()

	logs := a.serverService.GetXrayLogs(c.PostForm("date"), page, c.PostForm("email"), c.PostForm("filter"),
		c.PostForm("showDirect"), c.PostForm("showBlocked"), c.PostForm("showProxy"), freedoms, blackholes)
	jsonObj(c, logs, nil)
}

// downloadXrayLogs streams every entry of the selected day, a day of the
// panel's time zone, that matches the viewer's filters as a text file.
func (a *ServerController) downloadXrayLogs(c *gin.Context) {
	freedoms, blackholes := a.xrayOutboundTags()
	day := a.serverService.ResolveXrayLogDay(c.PostForm("date"))
	email := c.PostForm("email")

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+xrayLogFilename(day, email)+`"`)
	c.Status(http.StatusOK)

	err := a.serverService.ExportXrayLogs(c.Writer, day, email, c.PostForm("filter"),
		c.PostForm("showDirect"), c.PostForm("showBlocked"), c.PostForm("showProxy"), freedoms, blackholes)
	if err != nil {
		logger.Warning("Failed to export Xray logs:", err)
	}
}

// xrayLogFilename names an exported log after its day and, when one is
// selected, its client. The client name is user-controlled and ends up in a
// response header, so everything outside a plain filename charset is replaced.
func xrayLogFilename(day string, email string) string {
	if day == "" {
		return "xray.log"
	}
	name := "xray-" + day
	if email != "" {
		name += "-" + unsafeFilenameChars.ReplaceAllString(email, "_")
	}
	return name + ".log"
}

// xrayOutboundTags returns the tags of the freedom and blackhole outbounds in
// the Xray config, which decide whether a logged connection counts as direct
// or blocked.
func (a *ServerController) xrayOutboundTags() (freedoms []string, blackholes []string) {
	config, err := a.settingService.GetDefaultXrayConfig()
	if err == nil && config != nil {
		if cfgMap, ok := config.(map[string]any); ok {
			if outbounds, ok := cfgMap["outbounds"].([]any); ok {
				for _, outbound := range outbounds {
					if obMap, ok := outbound.(map[string]any); ok {
						switch obMap["protocol"] {
						case "freedom":
							if tag, ok := obMap["tag"].(string); ok {
								freedoms = append(freedoms, tag)
							}
						case "blackhole":
							if tag, ok := obMap["tag"].(string); ok {
								blackholes = append(blackholes, tag)
							}
						}
					}
				}
			}
		}
	}

	if len(freedoms) == 0 {
		freedoms = []string{"direct"}
	}
	if len(blackholes) == 0 {
		blackholes = []string{"blocked"}
	}
	return freedoms, blackholes
}

// getConfigJson retrieves the Xray configuration as JSON.
func (a *ServerController) getConfigJson(c *gin.Context) {
	configJson, err := a.serverService.GetConfigJson()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.getConfigError"), err)
		return
	}
	jsonObj(c, configJson, nil)
}

// getDb downloads the database file.
func (a *ServerController) getDb(c *gin.Context) {
	db, err := a.serverService.GetDb()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.getDatabaseError"), err)
		return
	}

	filename := "space-ui.db"

	if !isValidFilename(filename) {
		c.AbortWithError(http.StatusBadRequest, fmt.Errorf("invalid filename"))
		return
	}

	// Set the headers for the response
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", "attachment; filename="+filename)

	// Write the file contents to the response
	c.Writer.Write(db)
}

func isValidFilename(filename string) bool {
	// Validate that the filename only contains allowed characters
	return filenameRegex.MatchString(filename)
}

// importDB imports a database file: it is checked now, and the panel's
// restart, a moment after the answer, puts it in place with the panel
// stopped and starts the panel and Xray on it. Behind REALITY this request
// runs through Xray, which the restart stops.
func (a *ServerController) importDB(c *gin.Context) {
	// Get the file from the request body
	file, _, err := c.Request.FormFile("db")
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.readDatabaseError"), err)
		return
	}
	defer file.Close()
	tempPath, err := a.serverService.PrepareDBImport(file)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.importDatabaseError"), err)
		return
	}
	service.QueueDBImport(tempPath)
	if err := a.panelService.RestartPanel(time.Second); err != nil {
		jsonMsg(c, I18nWeb(c, "pages.index.importDatabaseError"), err)
		return
	}
	jsonObj(c, I18nWeb(c, "pages.index.importDatabaseSuccess"), nil)
}

// importResult tells what went wrong with the last database import, "" if
// nothing.
func (a *ServerController) importResult(c *gin.Context) {
	jsonObj(c, gin.H{"error": service.LastDBImportError()}, nil)
}

// getNewX25519Cert generates a new X25519 certificate.
func (a *ServerController) getNewX25519Cert(c *gin.Context) {
	cert, err := a.serverService.GetNewX25519Cert()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.getNewX25519CertError"), err)
		return
	}
	jsonObj(c, cert, nil)
}

// getNewmldsa65 generates a new ML-DSA-65 key.
func (a *ServerController) getNewmldsa65(c *gin.Context) {
	cert, err := a.serverService.GetNewmldsa65()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.getNewmldsa65Error"), err)
		return
	}
	jsonObj(c, cert, nil)
}

// getNewEchCert generates a new ECH certificate for the given SNI.
func (a *ServerController) getNewEchCert(c *gin.Context) {
	sni := c.PostForm("sni")
	cert, err := a.serverService.GetNewEchCert(sni)
	if err != nil {
		jsonMsg(c, "get ech certificate", err)
		return
	}
	jsonObj(c, cert, nil)
}

// getNewVlessEnc generates a new VLESS encryption key.
func (a *ServerController) getNewVlessEnc(c *gin.Context) {
	out, err := a.serverService.GetNewVlessEnc()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.getNewVlessEncError"), err)
		return
	}
	jsonObj(c, out, nil)
}

// getNewUUID generates a new UUID.
func (a *ServerController) getNewUUID(c *gin.Context) {
	uuidResp, err := a.serverService.GetNewUUID()
	if err != nil {
		jsonMsg(c, "Failed to generate UUID", err)
		return
	}

	jsonObj(c, uuidResp, nil)
}

// getNewmlkem768 generates a new ML-KEM-768 key.
func (a *ServerController) getNewmlkem768(c *gin.Context) {
	out, err := a.serverService.GetNewmlkem768()
	if err != nil {
		jsonMsg(c, "Failed to generate mlkem768 keys", err)
		return
	}
	jsonObj(c, out, nil)
}
