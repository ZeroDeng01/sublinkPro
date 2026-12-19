package scheduler

import (
	"context"
	"fmt"
	"github.com/robfig/cron/v3"
	"sublink/models"
	"sublink/node"
	"sublink/services/notifications"
	"sublink/utils"
)

// ExecuteSubscriptionTask 执行订阅任务的具体业务逻辑
func ExecuteSubscriptionTask(id int, url string, subName string) {
	ExecuteSubscriptionTaskWithTrigger(id, url, subName, models.TaskTriggerScheduled)
}

// ExecuteSubscriptionTaskWithTrigger 执行订阅任务（带触发类型）
func ExecuteSubscriptionTaskWithTrigger(id int, url string, subName string, trigger models.TaskTrigger) {
	if err := executeSubscriptionTask(id, url, subName, trigger, true, nil); err != nil {
		utils.Warn("订阅任务失败: %v", err)
	}
}

// StartSubscriptionPull starts a manual pull with a task that callers can query.
func StartSubscriptionPull(airport models.Airport, create func() (*models.Task, context.Context, error)) (string, error) {
	task, ctx, err := create()
	if err != nil {
		return "", err
	}
	go func() {
		if err := executeSubscriptionTask(airport.ID, airport.URL, airport.Name, models.TaskTriggerManual, true,
			&subscriptionExecution{task: task, ctx: ctx}); err != nil {
			utils.Warn("手动订阅任务失败: ID=%d, 任务ID=%s", airport.ID, task.ID)
		}
	}()
	return task.ID, nil
}

type subscriptionExecution struct {
	task *models.Task
	ctx  context.Context
}

// executeSubscriptionTask 提供可等待、可抑制检测联动的前置更新边界。
func executeSubscriptionTask(id int, url string, subName string, trigger models.TaskTrigger, followups bool, execution *subscriptionExecution) (runErr error) {
	utils.Info("执行获取订阅任务 - ID: %d, Trigger: %s", id, trigger)

	// 获取最新的机场配置，以便使用最新的代理设置
	var downloadWithProxy bool
	var proxyLink string
	var userAgent string
	var requestHeaders models.AirportRequestHeaders
	var fetchUsageInfo bool
	var skipTLSVerify bool

	airport, err := models.GetAirportByID(id)
	if err != nil {
		utils.Warn("获取机场配置失败 ID: %d, 使用默认设置: %v", id, err)
	} else {
		downloadWithProxy = airport.DownloadWithProxy
		proxyLink = airport.ProxyLink
		userAgent = airport.UserAgent
		requestHeaders = airport.RequestHeaders
		fetchUsageInfo = airport.FetchUsageInfo
		skipTLSVerify = airport.SkipTLSVerify
	}

	// 创建 TaskManager 任务和报告器
	tm := getTaskManager()
	var task *models.Task
	var ctx context.Context
	var createErr error
	if execution != nil {
		task, ctx = execution.task, execution.ctx
	} else {
		task, ctx, createErr = tm.CreateTask(models.TaskTypeSubUpdate, subName, trigger, 0)
	}

	var reporter node.TaskReporter
	if createErr != nil {
		utils.Warn("创建订阅更新任务失败: %v，将使用降级模式", createErr)
		reporter = nil             // 使用 nil，将在 sub.go 中降级为 NoOpTaskReporter
		ctx = context.Background() // 降级情况下使用 Background context
	} else {
		reporter = NewTaskManagerReporter(tm, task.ID)

		// 添加全局 panic 保护
		defer func() {
			if r := recover(); r != nil {
				utils.Error("订阅任务执行发生 panic, 任务ID: %s, 机场ID: %d", task.ID, id)
				runErr = fmt.Errorf("任务异常崩溃: %v", r)
				reporter.ReportFail(runErr.Error())
			}
		}()

		// 在调用前快速检查任务是否已被取消
		select {
		case <-ctx.Done():
			utils.Info("任务在执行前已被取消: %s", subName)
			return ctx.Err()
		default:
		}
	}

	changedNodeIDs, usageInfo, err := node.LoadClashConfigFromURLWithReporter(ctx, id, url, subName, downloadWithProxy, proxyLink, userAgent, requestHeaders, reporter, fetchUsageInfo, skipTLSVerify)
	if err != nil {
		// 仅在失败时发送通知，成功通知由 node/sub.go 中的 scheduleClashToNodeLinks 发送
		// 这样可以避免重复通知，且成功通知包含更详细的节点统计信息
		if reporter != nil {
			reporter.ReportFail(err.Error())
		}
		notifications.Publish("subscription.sync_failed", notifications.Payload{
			Title:   "订阅更新失败",
			Message: fmt.Sprintf("订阅 [%s] 更新失败: %v", subName, err),
			Data: map[string]any{
				"id":     id,
				"name":   subName,
				"status": "error",
			},
		})
		return err
	}

	// 加载器已返回真实失败/取消错误；成功 ReportComplete 也会主动取消任务 context，
	// 此处不能再据 ctx.Err() 否定成功，否则用量、标签及后续检测都会被跳过。

	// 更新用量信息（如果开启了获取用量信息且成功获取到）
	if fetchUsageInfo && usageInfo != nil && airport != nil {
		if updateErr := airport.UpdateUsageInfo(usageInfo.Upload, usageInfo.Download, usageInfo.Total, usageInfo.Expire); updateErr != nil {
			utils.Warn("更新机场用量信息失败 ID: %d: %v", id, updateErr)
		} else {
			utils.Info("成功更新机场 [%s] 用量信息", subName)
		}
	}

	// 标签属于节点更新边界，完成后才解析按标签筛选的自动检测范围。
	applySubscriptionUpdateTags(id)

	if !followups {
		return nil
	}
	go RunNodeCheckJobsAfterAirportUpdate(id)

	// 订阅更新成功后，如机场开启“更新后检测”，则立即按指定策略补做一次机场内节点检测。
	if airport != nil && airport.UpdateAfterDetect && airport.UpdateAfterDetectProfileID > 0 {
		profileID := airport.UpdateAfterDetectProfileID
		changedOnly := airport.UpdateAfterDetectChangedOnly
		go func(airportID int, airportName string, nodeCheckProfileID int, changedNodeIDs []int, changedOnly bool) {
			nodeIDs, shouldRun, listErr := resolveUpdateAfterDetectNodeIDs(airportID, changedNodeIDs, changedOnly)
			if listErr != nil {
				utils.Warn("获取机场节点失败，跳过更新后检测 - ID: %d, Error: %v", airportID, listErr)
				return
			}
			if !shouldRun {
				if changedOnly {
					utils.Info("机场 [%s] 开启了仅检测变化/新增节点，但本次更新没有变化/新增节点，跳过更新后检测", airportName)
				} else {
					utils.Warn("机场 [%s] 更新后检测已启用，但没有可检测节点", airportName)
				}
				return
			}

			if changedOnly {
				utils.Info("机场 [%s] 订阅更新完成，仅检测 %d 个变化/新增节点，策略 ID: %d", airportName, len(nodeIDs), nodeCheckProfileID)
			} else {
				utils.Info("机场 [%s] 订阅更新完成，立即执行节点检测策略 ID: %d", airportName, nodeCheckProfileID)
			}

			ExecuteNodeCheckWithProfile(nodeCheckProfileID, nodeIDs, models.TaskTriggerAirportUpdate)
		}(id, subName, profileID, changedNodeIDs, changedOnly)
	}
	return nil
}

// resolveUpdateAfterDetectNodeIDs 解析更新后检测的目标节点；仅检测变化节点时，空变更代表跳过检测而不是回退到全机场。
func resolveUpdateAfterDetectNodeIDs(airportID int, changedNodeIDs []int, changedOnly bool) ([]int, bool, error) {
	if changedOnly {
		if len(changedNodeIDs) == 0 {
			return nil, false, nil
		}
		return changedNodeIDs, true, nil
	}

	updatedNodes, err := models.ListBySourceID(airportID)
	if err != nil {
		return nil, false, err
	}
	if len(updatedNodes) == 0 {
		return nil, false, nil
	}

	nodeIDs := make([]int, 0, len(updatedNodes))
	for _, n := range updatedNodes {
		nodeIDs = append(nodeIDs, n.ID)
	}
	return nodeIDs, true, nil
}

// applySubscriptionUpdateTags 保证按标签检测不会漏掉本次更新刚分配标签的节点。
func applySubscriptionUpdateTags(id int) {
	nodes, err := models.ListBySourceID(id)
	if err != nil {
		utils.Warn("加载更新后标签节点失败: %v", err)
		return
	}
	if len(nodes) > 0 {
		applyAutoTagRules(nodes, "subscription_update")
	}
}

func ValidAirportCron(expr string) bool {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	_, err := parser.Parse(expr)
	return err == nil
}

// BatchConfigureAirports applies changes and synchronizes their cron entries.
func (sm *SchedulerManager) BatchConfigureAirports(ids []int, params models.AirportBatchUpdateParams) ([]models.Airport, error) {
	airports, err := models.BatchUpdateAirports(ids, params)
	if err != nil || !params.ApplySchedule {
		return airports, err
	}
	for _, airport := range airports {
		if err := sm.UpdateJob(airport.ID, airport.CronExpr, airport.Enabled, airport.URL, airport.Name); err != nil {
			return airports, err
		}
	}
	return airports, nil
}
