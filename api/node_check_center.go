package api

import (
	"strconv"
	"strings"
	"sublink/models"
	"sublink/services/scheduler"
	"sublink/utils"
	"time"

	"github.com/gin-gonic/gin"
)

type nodeCheckJobView struct {
	models.NodeCheckJob
	Legacy      bool       `json:"legacy"`
	Running     bool       `json:"running"`
	NextRunTime *time.Time `json:"nextRunTime"`
}

// legacyCheckJob 映射而非复制旧调度，避免升级后双跑；ID 负值与独立任务隔离。
func legacyCheckJob(p models.NodeCheckProfile) nodeCheckJobView {
	scope := "all"
	if p.Groups != "" || p.Tags != "" {
		scope = "filtered"
	}
	return nodeCheckJobView{NodeCheckJob: models.NodeCheckJob{ID: -p.ID, Name: p.Name, ProfileID: p.ID, Enabled: p.Enabled, Trigger: "scheduled", CronExpr: p.CronExpr, Scope: scope, AirportIDs: []int{}, Groups: p.GetGroups(), Tags: p.GetTags(), LastRunTime: p.LastRunTime}, Legacy: true, NextRunTime: p.NextRunTime}
}

func ListNodeCheckJobs(c *gin.Context) {
	jobs, err := models.ListNodeCheckJobs()
	if err != nil {
		utils.FailWithMsg(c, "获取自动任务失败")
		return
	}
	views := make([]nodeCheckJobView, 0, len(jobs))
	for _, job := range jobs {
		views = append(views, nodeCheckJobView{NodeCheckJob: job, Running: scheduler.NodeCheckJobRunning(job.ID), NextRunTime: scheduler.GetSchedulerManager().NodeCheckJobNextRun(job.ID)})
	}
	profiles, _ := (&models.NodeCheckProfile{}).List()
	for _, p := range profiles {
		if p.Enabled || p.CronExpr != "" {
			views = append(views, legacyCheckJob(p))
		}
	}
	utils.OkDetailed(c, "获取成功", gin.H{"items": views, "timezone": time.Now().Format("MST -07:00")})
}

func SaveNodeCheckJob(c *gin.Context) {
	defer scheduler.LockNodeCheckConfig()()
	var job models.NodeCheckJob
	if err := c.ShouldBindJSON(&job); err != nil {
		utils.FailWithMsg(c, "自动任务参数错误")
		return
	}
	id := 0
	if c.Param("id") != "" {
		var err error
		id, err = strconv.Atoi(c.Param("id"))
		if err != nil || id == 0 {
			utils.FailWithMsg(c, "无效的任务ID")
			return
		}
	}
	if id < 0 {
		saveLegacyCheckJob(c, id, job)
		return
	}
	if err := scheduler.SaveNodeCheckJobConfig(id, &job); err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	utils.OkDetailed(c, "保存成功", job)
}

func saveLegacyCheckJob(c *gin.Context, id int, job models.NodeCheckJob) {
	p, err := models.GetNodeCheckProfileByID(-id)
	if err != nil {
		utils.FailWithMsg(c, "兼容任务不存在")
		return
	}
	// 兼容任务始终绑定原方案；更换方案或事件编排请新建独立任务。
	if job.ProfileID != p.ID || job.Trigger != "scheduled" || (job.Scope != "all" && job.Scope != "filtered") || len(job.AirportIDs) > 0 || job.UpdateBeforeCheck {
		utils.FailWithMsg(c, "兼容任务仅支持原方案的定时与分组/标签范围，请新建独立任务以使用高级编排")
		return
	}
	// 暂停并清空 Cron 仅免除调度校验，不能绕过范围校验而把空 filtered 扩成全库。
	validation := job
	validation.Name = p.Name
	if !job.Enabled && strings.TrimSpace(job.CronExpr) == "" {
		validation.Trigger = "airport_update"
	}
	if err := validation.Validate(); err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	old := *p
	p.Enabled = job.Enabled
	p.CronExpr = job.CronExpr
	p.SetGroups(job.Groups)
	p.SetTags(job.Tags)
	if err := p.Update(); err != nil {
		utils.FailWithMsg(c, "保存兼容任务失败")
		return
	}
	if err := scheduler.GetSchedulerManager().UpdateNodeCheckProfileJob(p.ID, p.CronExpr, p.Enabled); err != nil {
		if rollbackErr := old.Update(); rollbackErr != nil {
			utils.Error("回滚兼容任务失败: %v", rollbackErr)
		}
		utils.FailWithMsg(c, err.Error())
		return
	}
	utils.OkDetailed(c, "保存成功", legacyCheckJob(*p))
}

func DeleteNodeCheckJob(c *gin.Context) {
	defer scheduler.LockNodeCheckConfig()()
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id == 0 {
		utils.FailWithMsg(c, "无效的任务ID")
		return
	}
	if id < 0 {
		p, err := models.GetNodeCheckProfileByID(-id)
		if err != nil {
			utils.FailWithMsg(c, "兼容任务不存在")
			return
		}
		p.Enabled = false
		p.CronExpr = ""
		if err := p.Update(); err != nil {
			utils.FailWithMsg(c, "删除兼容任务失败")
			return
		}
		scheduler.GetSchedulerManager().RemoveNodeCheckProfileJob(p.ID)
	} else {
		if err := scheduler.DeleteNodeCheckJobConfig(id); err != nil {
			utils.FailWithMsg(c, err.Error())
			return
		}
	}
	utils.OkWithMsg(c, "删除成功")
}

func RunNodeCheckJob(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id == 0 {
		utils.FailWithMsg(c, "无效的任务ID")
		return
	}
	if id < 0 {
		if _, err := models.GetNodeCheckProfileByID(-id); err != nil {
			utils.FailWithMsg(c, "兼容任务不存在")
			return
		}
		go scheduler.ExecuteNodeCheckWithProfile(-id, nil, models.TaskTriggerManual)
	} else if err := scheduler.StartNodeCheckJob(id, models.TaskTriggerManual, 0); err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	utils.OkWithMsg(c, "节点检测任务已启动")
}
