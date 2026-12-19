package scheduler

import (
	"context"
	"fmt"
	"sublink/constants"
	"sublink/models"
	"sublink/node"
	"sublink/services/geoip"
	"sublink/services/mihomo"
	"sublink/services/notifications"
	"sublink/services/unlock"
	"sublink/utils"
	"sync"
	"sync/atomic"
	"time"
)

func resetNodeQualityInfo(node *models.Node) {
	node.IsBroadcast = false
	node.IsResidential = false
	node.FraudScore = -1
	node.QualityStatus = models.QualityStatusUntested
	node.QualityFamily = ""
}

func applyNodeQualityInfo(node *models.Node, quality *mihomo.QualityCheckResult) {
	if quality == nil {
		resetNodeQualityInfo(node)
		return
	}
	node.QualityStatus = quality.Status
	node.QualityFamily = quality.Family
	if quality.Status == models.QualityStatusSuccess {
		node.IsBroadcast = quality.IsBroadcast
		node.IsResidential = quality.IsResidential
		node.FraudScore = quality.FraudScore
		return
	}
	node.IsBroadcast = false
	node.IsResidential = false
	node.FraudScore = -1
}

// RunSpeedTestWithConfig 使用指定配置执行节点测速（并发安全）
// 每个任务使用独立的配置实例，完全避免配置覆盖问题
// 采用两阶段测试策略：阶段一并发测延迟，阶段二低并发测速度
func RunSpeedTestWithConfig(nodes []models.Node, trigger models.TaskTrigger, profileName string, config *SpeedTestConfig) error {
	if len(nodes) == 0 {
		utils.Warn("没有要检测的节点")
		return fmt.Errorf("没有要检测的节点")
	}

	// 使用 TaskManager 创建任务
	tm := getTaskManager()
	task, ctx, err := tm.CreateTask(models.TaskTypeSpeedTest, profileName, trigger, len(nodes))
	if err != nil {
		utils.Error("创建检测任务失败: %v", err)
		return err
	}
	return runSpeedTestTask(ctx, task.ID, nodes, trigger, profileName, config)
}

func runSpeedTestTask(ctx context.Context, taskID string, nodes []models.Node, trigger models.TaskTrigger, profileName string, config *SpeedTestConfig) (runErr error) {
	tm := getTaskManager()
	totalNodes := len(nodes)
	utils.Info("开始执行节点检测，总节点数: %d, 触发类型: %s, 策略: %s", totalNodes, trigger, profileName)

	// 确保任务结束时清理
	defer func() {
		if r := recover(); r != nil {
			utils.Error("测速任务执行过程中发生严重错误: %v", r)
			runErr = fmt.Errorf("任务执行异常: %v", r)
			_ = tm.FailTask(taskID, runErr.Error())
		}
	}()

	// 检查是否已被取消
	if ctx.Err() != nil {
		utils.Info("任务已被取消: %s", taskID)
		return ctx.Err()
	}

	// 从配置对象读取参数（并发安全，不再访问全局Settings）
	speedTestUrl := config.SpeedTestURL
	latencyTestUrl := config.LatencyTestURL
	if latencyTestUrl == "" {
		latencyTestUrl = speedTestUrl
	}
	speedTestTimeout := config.Timeout
	if speedTestTimeout == 0 {
		speedTestTimeout = 5 * time.Second
	}

	// 获取测速模式
	speedTestMode := config.Mode

	// 从配置对象读取检测参数（并发安全）
	detectCountry := config.DetectCountry
	landingIPUrl := config.LandingIPURL
	if landingIPUrl == "" {
		landingIPUrl = "https://api.ipify.org"
	}
	detectQuality := config.DetectQuality
	qualityCheckURL := config.QualityCheckURL
	if qualityCheckURL == "" {
		qualityCheckURL = "https://my.123169.xyz/v1/info"
	}
	detectUnlock := config.DetectUnlock
	unlockProviders := models.NormalizeUnlockProviders(config.UnlockProviders)

	// 流量统计开关
	trafficByGroup := config.TrafficByGroup
	trafficBySource := config.TrafficBySource
	trafficByNode := config.TrafficByNode

	// 握手时间设置
	includeHandshake := config.IncludeHandshake

	// 速度记录模式
	speedRecordMode := config.SpeedRecordMode
	if speedRecordMode == "" {
		speedRecordMode = "average"
	}

	// 峰值采样间隔
	peakSampleInterval := config.PeakSampleInterval
	if peakSampleInterval == 0 {
		peakSampleInterval = 100
	}

	// 持久化Host
	persistHost := config.PersistHost

	// 延迟测试并发数
	const maxConcurrency = 1000
	latencyConcurrency := config.LatencyConcurrency

	// 标记是否使用动态并发
	useAdaptiveLatency := config.LatencyConcurrency == 0
	var latencyController AdaptiveConcurrencyController
	if useAdaptiveLatency {
		latencyController = newAdaptiveConcurrencyController(AdaptiveTypeLatency, totalNodes)
		latencyConcurrency = latencyController.GetCurrentConcurrency()
	} else {
		if latencyConcurrency > maxConcurrency {
			utils.Warn("警告: 延迟并发数 %d 超过最大限制，已调整为 %d", latencyConcurrency, maxConcurrency)
			latencyConcurrency = maxConcurrency
		}
	}

	// 速度测试并发数
	speedConcurrency := config.SpeedConcurrency

	// 标记是否使用动态并发（0=自动模式）
	useAdaptiveSpeed := config.SpeedConcurrency == 0
	var speedController AdaptiveConcurrencyController
	if useAdaptiveSpeed {
		// 动态模式：从控制器获取初始并发数
		speedController = newAdaptiveConcurrencyController(AdaptiveTypeSpeed, totalNodes)
		speedConcurrency = speedController.GetCurrentConcurrency()
	} else {
		// 固定模式：确保有效的默认值并限制最大值
		// 硬性并发上限：速度测试不应超过32以避免带宽竞争
		const maxSpeedConcurrency = 32
		if speedConcurrency > maxSpeedConcurrency {
			utils.Warn("警告: 速度并发数 %d 超过安全上限，已调整为 %d", speedConcurrency, maxSpeedConcurrency)
			speedConcurrency = maxSpeedConcurrency
		}
	}

	// 结果统计
	var successCount, failCount int32
	var completedCount int32
	var cancelled bool
	var mu sync.Mutex

	// 流量统计累加器（内存累计，测速结束时写入数据库）
	type trafficAccumulator struct {
		totalBytes   int64
		groupBytes   map[string]int64 // 按分组统计（可选）
		sourceBytes  map[string]int64 // 按来源统计（可选）
		nodeBytes    map[int]int64    // 按节点统计（可选，nodeID -> bytes）
		enableGroup  bool
		enableSource bool
		enableNode   bool
		mutex        sync.Mutex
	}
	trafficAcc := &trafficAccumulator{
		groupBytes:   make(map[string]int64),
		sourceBytes:  make(map[string]int64),
		nodeBytes:    make(map[int]int64),
		enableGroup:  trafficByGroup,
		enableSource: trafficBySource,
		enableNode:   trafficByNode,
	}

	// 节点结果存储（用于阶段二）
	type nodeResult struct {
		node             models.Node
		latency          int
		err              error
		unlock           models.UnlockSummary
		dialer           mihomo.CheckDialer
		invalidDialer    bool
		failedWithDialer bool
	}
	nodeResults := make([]nodeResult, len(nodes))
	airportDialers := models.AirportTestDialerIDs()

	// 批量收集：测速结果列表（任务完成后批量写入数据库）
	speedTestResults := make([]models.SpeedTestResult, 0, len(nodes))

	// 批量收集：Host映射信息（测速成功时收集，任务完成后批量保存）
	hostMappings := make([]models.HostMappingInfo, 0)
	var hostMu sync.Mutex

	// ========== 阶段一：延迟测试 ==========
	utils.Info("阶段一：开始延迟测试，并发数: %d（动态: %v），UnifiedDelay: %v", latencyConcurrency, useAdaptiveLatency, !includeHandshake)

	// 固定并发模式的 semaphore（仅在非动态模式下使用）
	var latencySem chan struct{}
	if !useAdaptiveLatency {
		latencySem = make(chan struct{}, latencyConcurrency)
	}

	// 仅 TCP 模式并发解锁，每个任务最多同时检测 4 个节点，避免与下载测速争抢带宽。
	var unlockSem chan struct{}
	if speedTestMode == "tcp" && detectUnlock {
		unlockSem = make(chan struct{}, 4)
	}
	var latencyWg sync.WaitGroup

	for i, node := range nodes {
		// 检查任务是否被取消
		select {
		case <-ctx.Done():
			mu.Lock()
			cancelled = true
			mu.Unlock()
			utils.Debug("任务被取消，停止新的延迟测试")
		default:
		}

		if cancelled {
			break
		}

		latencyWg.Add(1)

		// 根据是否使用动态并发选择不同的获取方式
		if useAdaptiveLatency && latencyController != nil {
			// 使用带延迟的获取方式，平滑任务启动
			latencyController.AcquireWithDelay()
		} else {
			latencySem <- struct{}{}
		}

		go func(idx int, n models.Node) {
			defer latencyWg.Done()
			defer func() {
				if useAdaptiveLatency && latencyController != nil {
					latencyController.ReleaseDynamic()
				} else {
					<-latencySem
				}
			}()

			// 在 goroutine 内再次检查取消状态
			select {
			case <-ctx.Done():
				return
			default:
			}

			// 使用 Mihomo URLTest 测量延迟
			// TCP模式下需要检测IP（因为没有速度测试阶段），mihomo模式在速度阶段检测
			detectIPInLatency := detectCountry && speedTestMode == "tcp"
			detectQualityInLatency := detectQuality && speedTestMode == "tcp"

			dialer, dialerErr := resolveTestDialer(n, airportDialers[n.SourceID])
			var latency int
			var landingIP string
			var qualityInfo *mihomo.QualityCheckResult
			err := dialerErr
			if err == nil {
				latency, landingIP, qualityInfo, err = mihomo.MihomoDelayTest(
					n.Link, latencyTestUrl, speedTestTimeout, includeHandshake,
					detectIPInLatency, landingIPUrl, detectQualityInLatency, qualityCheckURL, dialer,
				)
			}

			// TCP模式下先更新落地IP和国家，供解锁检测使用
			if detectIPInLatency && landingIP != "" {
				n.LandingIP = landingIP
				countryCode, geoErr := geoip.GetCountryISOCode(landingIP)
				if geoErr == nil && countryCode != "" {
					n.LinkCountry = countryCode
					utils.Debug("节点 [%s] 落地IP: %s, 国家: %s", n.Name, landingIP, countryCode)
				}
			}

			// 在结果锁外检测解锁。延迟测试失败的节点仍可能访问部分平台。
			if unlockSem != nil && dialerErr == nil {
				select {
				case unlockSem <- struct{}{}:
				case <-ctx.Done():
					return
				}
				if ctx.Err() == nil {
					summary := unlock.CheckUnlock(n.Link, speedTestTimeout, n.LinkCountry, unlockProviders, dialer)
					n.UnlockSummary = models.BuildUnlockSummaryJSON(summary)
					n.UnlockCheckAt = summary.UpdatedAt
				}
				<-unlockSem
			}

			mu.Lock()
			defer mu.Unlock()

			// 再次检查取消状态
			if ctx.Err() != nil {
				return
			}

			failedWithDialer := err != nil && (dialerErr != nil || dialer.Name != "")
			nodeResults[idx] = nodeResult{
				node: n, latency: latency, err: err, dialer: dialer,
				invalidDialer: dialerErr != nil, failedWithDialer: failedWithDialer,
			}
			currentCompleted := int(completedCount) + 1
			completedCount++

			// 向自适应控制器报告结果
			if useAdaptiveLatency && latencyController != nil {
				if err != nil {
					latencyController.ReportFailure()
				} else {
					latencyController.ReportSuccess(latency)
				}
				// 每N个任务检查一次是否需要调整
				if currentCompleted%latencyAdjustCheckInterval == 0 {
					latencyController.MaybeAdjust()
				}
			}

			// TCP模式下收集结果（稍后批量写入）
			if speedTestMode == "tcp" {
				preserveSpeed := config.PreserveSpeedResult
				if detectQualityInLatency && dialerErr == nil {
					applyNodeQualityInfo(&n, qualityInfo)
				}
				if err != nil {
					failCount++
					utils.Debug("节点 [%s] 延迟测试失败: %v", n.Name, err)
					if !preserveSpeed {
						n.Speed = -1
						n.SpeedStatus = constants.StatusUntested // TCP模式不测速度
					}
					n.DelayTime = -1
					n.DelayStatus = constants.StatusTimeout
					if dialerErr != nil {
						n.DelayStatus = constants.StatusError
					}
				} else {
					successCount++
					utils.Debug("节点 [%s] 延迟测试成功: %d ms", n.Name, latency)
					if !preserveSpeed {
						n.Speed = 0 // TCP模式不测速度
						n.SpeedStatus = constants.StatusUntested
					}
					n.DelayTime = latency
					n.DelayStatus = constants.StatusSuccess

					// 持久化Host：测速成功时从 link 解析服务器地址并解析DNS
					if persistHost {
						hostInfo := mihomo.GetProxyServerFromLink(n.Link)
						// 只处理域名，跳过已是IP的地址
						if hostInfo.Server != "" && !hostInfo.IsIP {
							if resolvedIP, dnsSource := mihomo.ResolveProxyHost(hostInfo.Server); resolvedIP != "" {
								hostMu.Lock()
								hostMappings = append(hostMappings, models.HostMappingInfo{
									Hostname:  hostInfo.Server,
									IP:        resolvedIP,
									NodeName:  n.Name,
									Group:     n.Group,
									Source:    n.Source,
									DNSSource: dnsSource,
								})
								hostMu.Unlock()
							}
						}
					}
				}

				n.LatencyCheckAt = time.Now().Format("2006-01-02 15:04:05")
				// 收集结果到批量更新列表（不再立即写数据库）
				speedTestResults = append(speedTestResults, models.SpeedTestResult{
					NodeID:          n.ID,
					Speed:           n.Speed,
					SpeedStatus:     n.SpeedStatus,
					DelayTime:       n.DelayTime,
					DelayStatus:     n.DelayStatus,
					LatencyCheckAt:  n.LatencyCheckAt,
					SpeedCheckAt:    "",
					LinkCountry:     n.LinkCountry,
					LandingIP:       n.LandingIP,
					SkipSpeedFields: preserveSpeed, // 标记是否跳过速度字段更新
					IsBroadcast:     n.IsBroadcast,
					IsResidential:   n.IsResidential,
					FraudScore:      n.FraudScore,
					QualityStatus:   n.QualityStatus,
					QualityFamily:   n.QualityFamily,
					UnlockSummary:   n.UnlockSummary,
					UnlockCheckAt:   n.UnlockCheckAt,
				})
			}

			// 更新任务进度
			var resultStatus string
			if err != nil {
				resultStatus = "failed"
			} else {
				resultStatus = "success"
			}
			// TCP模式: 进度即为实际完成数; mihomo模式: 延迟测试占前50%
			progressCurrent := currentCompleted
			progressTotal := totalNodes
			if speedTestMode != "tcp" {
				// mihomo模式下，延迟测试占前半部分
				progressTotal = totalNodes * 2
			}
			// 格式化节点显示项（包含分组和来源信息，方便手机端查看）
			currentItemDisplay := formatNodeDisplayItem(n.Name, n.Group, n.Source)
			resultData := map[string]any{"status": resultStatus, "phase": "latency", "latency": latency}
			if dialerErr != nil {
				resultData["error"] = dialerErr.Error()
			} else if failedWithDialer {
				resultData["error"] = "使用检测前置 " + dialer.Name + " 测量延迟失败"
			}
			if failedWithDialer {
				resultData["dialerFailure"] = map[string]string{"node": n.EffectiveName(), "dialer": dialer.Name}
			}
			_ = tm.UpdateProgress(taskID, progressCurrent, currentItemDisplay, resultData)

			// 同时更新任务的 Total（如果是 mihomo 模式）
			if speedTestMode != "tcp" && idx == 0 {
				_ = tm.UpdateTotal(taskID, progressTotal)
			}
		}(i, node)
	}
	latencyWg.Wait()
	utils.Info("阶段一完成：延迟测试结束")

	// 检查是否被取消
	if cancelled || ctx.Err() != nil {
		utils.Info("任务被取消，跳过阶段二 (已完成: %d/%d)", completedCount, totalNodes)
		_ = tm.UpdateProgress(taskID, int(completedCount), "已取消", nil)
		// 任务已被 CancelTask 标记为取消，无需再次更新
		runErr = fmt.Errorf("任务已取消")
		goto applyTags
	}

	// ========== 阶段二：速度测试（仅 mihomo 模式）==========
	if speedTestMode != "tcp" {
		utils.Info("阶段二：开始速度测试，并发数: %d（动态: %v）", speedConcurrency, useAdaptiveSpeed)

		// 重置进度计数器用于阶段二
		completedCount = 0

		// 固定并发模式的 semaphore（仅在非动态模式下使用）
		var speedSem chan struct{}
		if !useAdaptiveSpeed {
			speedSem = make(chan struct{}, speedConcurrency)
		}
		var speedWg sync.WaitGroup

		for i := range nodeResults {
			// 检查任务是否被取消
			select {
			case <-ctx.Done():
				mu.Lock()
				cancelled = true
				mu.Unlock()
				utils.Debug("任务被取消，停止新的速度测试")
			default:
			}

			if cancelled {
				break
			}

			nr := &nodeResults[i]
			// 跳过延迟测试失败的节点
			if nr.err != nil {
				mu.Lock()
				failCount++
				completedCount++
				if detectQuality && !nr.invalidDialer {
					resetNodeQualityInfo(&nr.node)
				}
				if detectUnlock && !nr.invalidDialer {
					nr.node.UnlockSummary = models.BuildUnlockSummaryJSON(nr.unlock)
					nr.node.UnlockCheckAt = nr.unlock.UpdatedAt
				}
				nr.node.Speed = -1
				nr.node.SpeedStatus = constants.StatusError // 因延迟失败无法测速
				nr.node.DelayTime = -1
				nr.node.DelayStatus = constants.StatusTimeout
				if nr.invalidDialer {
					nr.node.DelayStatus = constants.StatusError
				}
				nr.node.LatencyCheckAt = time.Now().Format("2006-01-02 15:04:05")
				// 收集结果到批量更新列表（不再立即写数据库）
				speedTestResults = append(speedTestResults, models.SpeedTestResult{
					NodeID:         nr.node.ID,
					Speed:          nr.node.Speed,
					SpeedStatus:    nr.node.SpeedStatus,
					DelayTime:      nr.node.DelayTime,
					DelayStatus:    nr.node.DelayStatus,
					LatencyCheckAt: nr.node.LatencyCheckAt,
					SpeedCheckAt:   "",
					LinkCountry:    nr.node.LinkCountry,
					LandingIP:      nr.node.LandingIP,
					IsBroadcast:    nr.node.IsBroadcast,
					IsResidential:  nr.node.IsResidential,
					FraudScore:     nr.node.FraudScore,
					QualityStatus:  nr.node.QualityStatus,
					QualityFamily:  nr.node.QualityFamily,
					UnlockSummary:  nr.node.UnlockSummary,
					UnlockCheckAt:  nr.node.UnlockCheckAt,
				})
				mu.Unlock()
				continue
			}

			speedWg.Add(1)

			// 根据是否使用动态并发选择不同的获取方式
			if useAdaptiveSpeed && speedController != nil {
				// 使用带延迟的获取方式，平滑任务启动
				speedController.AcquireWithDelay()
			} else {
				speedSem <- struct{}{}
			}

			go func(result *nodeResult) {
				defer speedWg.Done()
				defer func() {
					if useAdaptiveSpeed && speedController != nil {
						speedController.ReleaseDynamic()
					} else {
						<-speedSem
					}
				}()

				// 在 goroutine 内检查取消状态
				select {
				case <-ctx.Done():
					return
				default:
				}

				// 速度测试（延迟已在阶段一获取，同时可选检测落地IP）
				speed, _, bytesDownloaded, landingIP, qualityInfo, err := mihomo.MihomoSpeedTest(
					result.node.Link,
					speedTestUrl,
					speedTestTimeout,
					detectCountry,
					landingIPUrl,
					detectQuality,
					qualityCheckURL,
					speedRecordMode,
					peakSampleInterval,
					result.dialer,
				)

				mu.Lock()
				defer mu.Unlock()

				// 再次检查取消状态
				if cancelled {
					return
				}

				// 累计流量统计（仅速度测试阶段，根据开关控制）
				if bytesDownloaded > 0 {
					trafficAcc.mutex.Lock()
					trafficAcc.totalBytes += bytesDownloaded

					// 按分组统计（可选）
					if trafficAcc.enableGroup {
						group := result.node.Group
						if group == "" {
							group = "未分组"
						}
						trafficAcc.groupBytes[group] += bytesDownloaded
					}

					// 按来源统计（可选）
					if trafficAcc.enableSource {
						source := result.node.Source
						if source == "" || source == "manual" {
							source = "手动添加"
						}
						trafficAcc.sourceBytes[source] += bytesDownloaded
					}

					// 按节点统计（可选）
					if trafficAcc.enableNode {
						trafficAcc.nodeBytes[result.node.ID] += bytesDownloaded
					}
					trafficAcc.mutex.Unlock()
				}

				currentCompleted := int(atomic.AddInt32(&completedCount, 1))

				// 向自适应控制器报告结果
				if useAdaptiveSpeed && speedController != nil {
					if err != nil {
						speedController.ReportFailure()
					} else {
						speedController.ReportSuccess(int(speed * 100)) // 速度转换为整数以便统计
					}
					// 每N个任务检查一次是否需要调整（速度测试调整更频繁）
					if currentCompleted%speedAdjustCheckInterval == 0 {
						speedController.MaybeAdjust()
					}
				}

				var resultStatus string
				var resultData map[string]any

				if err != nil {
					atomic.AddInt32(&failCount, 1)
					result.failedWithDialer = result.dialer.Name != ""
					if detectQuality {
						resetNodeQualityInfo(&result.node)
					}
					utils.Debug("节点 [%s] 速度测试失败: %v (延迟: %d ms, 已下载: %s)", result.node.Name, err, result.latency, formatBytes(bytesDownloaded))
					result.node.Speed = -1
					result.node.SpeedStatus = constants.StatusError
					result.node.DelayTime = result.latency            // 保留延迟测试结果
					result.node.DelayStatus = constants.StatusSuccess // 延迟测试是成功的
					resultStatus = "failed"
					resultData = map[string]any{
						"speed":   -1,
						"latency": result.latency,
						"error":   err.Error(),
					}
					if result.failedWithDialer {
						resultData["dialerFailure"] = map[string]string{"node": result.node.EffectiveName(), "dialer": result.dialer.Name}
					}
				} else {
					atomic.AddInt32(&successCount, 1)
					if detectQuality {
						applyNodeQualityInfo(&result.node, qualityInfo)
					}
					utils.Debug("节点 [%s] 测速成功: 速度 %.2f MB/s, 延迟 %d ms, 流量消耗: %s", result.node.Name, speed, result.latency, formatBytes(bytesDownloaded))
					result.node.Speed = speed
					result.node.SpeedStatus = constants.StatusSuccess
					result.node.DelayTime = result.latency
					result.node.DelayStatus = constants.StatusSuccess
					resultStatus = "success"
					resultData = map[string]any{
						"speed":   speed,
						"latency": result.latency,
					}

					// 处理落地IP检测结果（已由MihomoSpeedTest内部完成）
					if landingIP != "" {
						result.node.LandingIP = landingIP
						countryCode, geoErr := geoip.GetCountryISOCode(landingIP)
						if geoErr == nil && countryCode != "" {
							result.node.LinkCountry = countryCode
							utils.Debug("节点 [%s] 落地IP: %s, 国家: %s", result.node.Name, landingIP, countryCode)
						}
					}

					// 持久化Host：测速成功时从 link 解析服务器地址并解析DNS
					if persistHost {
						hostInfo := mihomo.GetProxyServerFromLink(result.node.Link)
						// 只处理域名，跳过已是IP的地址
						if hostInfo.Server != "" && !hostInfo.IsIP {
							if resolvedIP, dnsSource := mihomo.ResolveProxyHost(hostInfo.Server); resolvedIP != "" {
								hostMu.Lock()
								hostMappings = append(hostMappings, models.HostMappingInfo{
									Hostname:  hostInfo.Server,
									IP:        resolvedIP,
									NodeName:  result.node.Name,
									Group:     result.node.Group,
									Source:    result.node.Source,
									DNSSource: dnsSource,
								})
								hostMu.Unlock()
							}
						}
					}
				}

				if detectUnlock {
					unlockSummary := unlock.CheckUnlock(result.node.Link, speedTestTimeout, result.node.LinkCountry, unlockProviders, result.dialer)
					result.unlock = unlockSummary
					result.node.UnlockSummary = models.BuildUnlockSummaryJSON(unlockSummary)
					result.node.UnlockCheckAt = unlockSummary.UpdatedAt
					resultData["unlock"] = unlockSummary
				}

				result.node.LatencyCheckAt = time.Now().Format("2006-01-02 15:04:05")
				result.node.SpeedCheckAt = time.Now().Format("2006-01-02 15:04:05")
				// 收集结果到批量更新列表（不再立即写数据库）
				speedTestResults = append(speedTestResults, models.SpeedTestResult{
					NodeID:         result.node.ID,
					Speed:          result.node.Speed,
					SpeedStatus:    result.node.SpeedStatus,
					DelayTime:      result.node.DelayTime,
					DelayStatus:    result.node.DelayStatus,
					LatencyCheckAt: result.node.LatencyCheckAt,
					SpeedCheckAt:   result.node.SpeedCheckAt,
					LinkCountry:    result.node.LinkCountry,
					LandingIP:      result.node.LandingIP,
					IsBroadcast:    result.node.IsBroadcast,
					IsResidential:  result.node.IsResidential,
					FraudScore:     result.node.FraudScore,
					QualityStatus:  result.node.QualityStatus,
					QualityFamily:  result.node.QualityFamily,
					UnlockSummary:  result.node.UnlockSummary,
					UnlockCheckAt:  result.node.UnlockCheckAt,
				})

				// 获取当前流量统计（用于实时显示）
				trafficAcc.mutex.Lock()
				currentTrafficTotal := trafficAcc.totalBytes
				currentTrafficFormatted := formatBytes(currentTrafficTotal)
				trafficAcc.mutex.Unlock()

				// 更新任务进度（速度测试占后50%）
				// 格式化节点显示项（包含分组和来源信息，方便手机端查看）
				currentItemDisplay := formatNodeDisplayItem(result.node.Name, result.node.Group, result.node.Source)
				_ = tm.UpdateProgress(taskID, totalNodes+currentCompleted, currentItemDisplay, map[string]any{
					"status":  resultStatus,
					"phase":   "speed",
					"speed":   result.node.Speed,
					"latency": result.latency,
					"data":    resultData,
					"traffic": map[string]any{
						"totalBytes":     currentTrafficTotal,
						"totalFormatted": currentTrafficFormatted,
					},
				})
			}(nr)
		}
		speedWg.Wait()
		utils.Info("阶段二完成：速度测试结束")
	}

	// 检查最终是否被取消
	if cancelled || ctx.Err() != nil {
		utils.Info("任务被取消")
		runErr = fmt.Errorf("任务已取消")
		goto applyTags
	}

	// 批量写入所有测速结果到数据库（一次性操作，减少数据库I/O）
	if len(speedTestResults) > 0 {
		if err := models.BatchUpdateSpeedResults(speedTestResults); err != nil {
			utils.Error("批量更新测速结果失败: %v", err)
			_ = tm.FailTask(taskID, "保存检测结果失败: "+err.Error())
			return err
		} else {
			utils.Debug("批量更新测速结果成功，共 %d 条记录", len(speedTestResults))
		}
	}

	// 批量保存Host映射到数据库（如果开启了持久化）
	if persistHost && len(hostMappings) > 0 {
		// 去重：同一个hostname可能被多个节点使用，只保留第一个
		uniqueHostMappings := make([]models.HostMappingInfo, 0, len(hostMappings))
		seenHostnames := make(map[string]bool)
		for _, m := range hostMappings {
			if !seenHostnames[m.Hostname] {
				seenHostnames[m.Hostname] = true
				uniqueHostMappings = append(uniqueHostMappings, m)
			}
		}
		// 异步保存，不阻塞测速任务完成
		go func(mappings []models.HostMappingInfo) {
			count, err := models.BatchUpsertHosts(mappings)
			if err != nil {
				utils.Error("批量保存Host映射失败: %v", err)
			} else if count > 0 {
				utils.Info("测速Host持久化: 成功处理 %d 条", count)
			}
		}(uniqueHostMappings)
	}

	// 完成任务
	{
		// 格式化流量统计数据
		trafficAcc.mutex.Lock()
		// 构建流量统计对象
		trafficData := map[string]any{
			"totalBytes":     trafficAcc.totalBytes,
			"totalFormatted": formatBytes(trafficAcc.totalBytes),
		}

		// 按分组统计（仅开关开启时包含）
		if trafficAcc.enableGroup && len(trafficAcc.groupBytes) > 0 {
			formattedGroupStats := make(map[string]map[string]any)
			for group, bytes := range trafficAcc.groupBytes {
				formattedGroupStats[group] = map[string]any{
					"bytes":     bytes,
					"formatted": formatBytes(bytes),
				}
			}
			trafficData["byGroup"] = formattedGroupStats
		}

		// 按来源统计（仅开关开启时包含）
		if trafficAcc.enableSource && len(trafficAcc.sourceBytes) > 0 {
			formattedSourceStats := make(map[string]map[string]any)
			for source, bytes := range trafficAcc.sourceBytes {
				formattedSourceStats[source] = map[string]any{
					"bytes":     bytes,
					"formatted": formatBytes(bytes),
				}
			}
			trafficData["bySource"] = formattedSourceStats
		}

		// 按节点统计（仅开关开启时包含，只存nodeID和bytes减少数据量）
		if trafficAcc.enableNode && len(trafficAcc.nodeBytes) > 0 {
			trafficData["byNode"] = trafficAcc.nodeBytes
		}

		trafficTotal := trafficAcc.totalBytes
		trafficAcc.mutex.Unlock()

		resultData := map[string]any{
			"success": successCount,
			"fail":    failCount,
			"total":   totalNodes,
			"traffic": trafficData,
		}
		var dialerFailureCount int
		for _, result := range nodeResults {
			if !result.failedWithDialer {
				continue
			}
			dialerFailureCount++
			if dialerFailureCount == 1 {
				resultData["dialerFailure"] = map[string]string{"node": result.node.EffectiveName(), "dialer": result.dialer.Name}
			}
		}
		if dialerFailureCount > 0 {
			resultData["dialerFailureCount"] = dialerFailureCount
		}
		if detectUnlock {
			unlockSummaries := make([]models.UnlockSummary, 0, len(speedTestResults))
			for _, item := range speedTestResults {
				summary := models.ParseUnlockSummary(item.UnlockSummary)
				if len(summary.Providers) == 0 {
					continue
				}
				unlockSummaries = append(unlockSummaries, summary)
			}
			resultData["unlockEnabled"] = true
			resultData["unlockProviders"] = unlockProviders
			resultData["unlock"] = models.BuildUnlockAggregate(unlockSummaries, unlockProviders)
		}
		utils.Info("测速任务完成 - 总计: %d, 成功: %d, 失败: %d, 流量: %s", totalNodes, successCount, failCount, formatBytes(trafficTotal))
		_ = tm.CompleteTask(taskID, fmt.Sprintf("测速完成 (成功: %d, 失败: %d, 流量: %s)", successCount, failCount, formatBytes(trafficTotal)), resultData)

		// 广播测速完成通知（让用户在通知中心看到）
		notifications.Publish("task.speed_test_completed", notifications.Payload{
			Title:   "节点测速完成",
			Message: fmt.Sprintf("测速完成: 成功 %d 个, 失败 %d 个, 消耗流量 %s", successCount, failCount, formatBytes(trafficTotal)),
			Data: map[string]any{
				"status":           "success",
				"success":          successCount,
				"success_count":    successCount,
				"fail":             failCount,
				"fail_count":       failCount,
				"total":            totalNodes,
				"traffic":          formatBytes(trafficTotal),
				"total_traffic_mb": float64(trafficTotal) / 1024 / 1024,
			},
		})
	}

applyTags:
	// 应用自动标签规则 - 测速完成后触发
	// 重新获取已测速节点的最新数据（包含更新后的速度/延迟值）
	go func() {
		// 收集测速节点的ID
		testedNodeIDs := make([]int, 0, len(nodes))
		for _, n := range nodes {
			testedNodeIDs = append(testedNodeIDs, n.ID)
		}

		// 从数据库/缓存获取最新的节点数据
		updatedNodes, err := models.GetNodesByIDs(testedNodeIDs)
		if err != nil {
			utils.Warn("获取测速节点最新数据失败: %v, 使用原始数据", err)
			applyAutoTagRules(nodes, "speed_test")
			return
		}

		applyAutoTagRules(updatedNodes, "speed_test")
	}()

	// 测速完成后后台静默刷新机场用量信息（测速会消耗流量）
	go func() {
		node.RefreshUsageForSubscriptionNodes(nodes)
	}()

	return runErr
}

// ExecuteNodeCheckWithProfile 使用指定策略执行节点检测
// profileID: 策略ID
// nodeIDs: 指定节点ID列表（可选，为空则按策略范围执行）
// trigger: 触发类型（手动/定时）
func ExecuteNodeCheckWithProfile(profileID int, nodeIDs []int, trigger models.TaskTrigger) {
	utils.Info("开始执行节点检测，策略ID: %d, 触发类型: %s", profileID, trigger)

	// 获取策略配置
	profile, err := models.GetNodeCheckProfileByID(profileID)
	if err != nil {
		utils.Error("获取节点检测策略失败: %v", err)
		return
	}

	// 获取节点列表
	var nodes []models.Node

	if len(nodeIDs) > 0 {
		// 使用指定的节点ID
		for _, id := range nodeIDs {
			var n models.Node
			n.ID = id
			if err := n.GetByID(); err == nil {
				nodes = append(nodes, n)
			}
		}
	} else {
		// 按策略范围获取节点
		groups := profile.GetGroups()
		tags := profile.GetTags()

		if len(groups) > 0 {
			nodes, err = new(models.Node).ListByGroups(groups)
			if err != nil {
				utils.Error("获取分组节点失败: %v", err)
				return
			}
			// 在分组基础上按标签过滤
			if len(tags) > 0 {
				nodes = models.FilterNodesByTags(nodes, tags)
			}
		} else if len(tags) > 0 {
			nodes, err = new(models.Node).ListByTags(tags)
			if err != nil {
				utils.Error("获取标签节点失败: %v", err)
				return
			}
		} else {
			nodes, err = new(models.Node).List()
			if err != nil {
				utils.Error("获取节点列表失败: %v", err)
				return
			}
		}
	}

	if len(nodes) == 0 {
		utils.Warn("没有符合条件的节点")
		return
	}

	// 从策略构建独立的配置对象（并发安全，完全避免全局状态共享）
	config := SpeedTestConfigFromProfile(profile)

	// 执行检测（使用策略名称作为任务名，传递独立配置）
	if err := RunSpeedTestWithConfig(nodes, trigger, profile.Name, config); err != nil {
		utils.Warn("节点检测结束: %v", err)
	}

	// 更新策略的上次执行时间（保留现有的下次执行时间）
	if err := profile.UpdateLastRunTime(new(time.Now())); err != nil {
		utils.Warn("更新策略执行时间失败: %v", err)
	}
}
