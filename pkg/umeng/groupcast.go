/*
Copyright 2024 The west2-online Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package umeng

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/bytedance/sonic"
	"go.uber.org/zap"

	"github.com/west2-online/fzuhelper-server/config"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/logger"
)

const (
	platformAndroid = "android"
	platformIOS     = "ios"
	platformHarmony = "harmony"
)

func getChannelProperties(title, content string) AndroidChannelProperties {
	return AndroidChannelProperties{
		ChannelActivity: config.Vendors.ChannelActivity,
		VivoPrivateMsgTemplate: VivoTemplateMsg{
			TemplateID: config.Vendors.Vivo.TemplateID,
			TemplateParameters: &VivoTemplateParameters{
				Title:   title,
				Content: content,
			},
		},
		OppoChannelID:           config.Vendors.Oppo.ChannelID,
		OppoCategory:            config.Vendors.Oppo.Category,
		OppoNotifyLevel:         config.Vendors.Oppo.NotifyLevel,
		HuaweiChannelImportance: config.Vendors.Huawei.ChannelImportance,
		HuaweiChannelCategory:   config.Vendors.Huawei.ChannelCategory,
		OppoPrivateMsgTemplate: OppoPrivateMsgTemplate{
			PrivateMsgTemplateID: config.Vendors.Oppo.PrivateMsgTemplate.PrivateMsgTemplateID,
			PrivateTitleParameters: OppoPrivateTitleParameters{
				Title: title,
			},
			PrivateContentParameters: OppoPrivateContentParameters{
				Content: content,
			},
		},
		LocalProperties: LocalProperties{
			ChannelID:   config.Vendors.LocalProperties.ChannelID,
			ChannelName: config.Vendors.LocalProperties.ChannelName,
		},
	}
}

// getXiaomiNoticeProperties 按推送类型从配置中选取小米模板，
// 模板参数直接取调用方透传的 keywords[0]，不做字符串反解
func getXiaomiNoticeProperties(pushType string, keywords []string, notice config.XiaomiNotice) (string, *XiaomiExtraProperties) {
	template, ok := notice[pushType]
	if !ok {
		return "", nil
	}
	if template.ChannelID == "" || template.TemplateID == "" || len(keywords) == 0 || keywords[0] == "" {
		logger.Warn("umeng.getXiaomiNoticeProperties: fallback to default channel",
			zap.String("push_type", pushType),
			zap.String("channel_id", template.ChannelID),
			zap.String("template_id", template.TemplateID),
			zap.Int("keywords", len(keywords)),
		)
		return "", nil
	}

	// 小米推送要求 extra.template_param 是 JSON 字符串而非 JSON 对象，
	// 例如 {"keywords1":"数据结构"}，MiPush 会按模板中预配置的 {$keywords1$} 变量拼装消息，
	// 因此这里先用 sonic.Marshal 把 map 序列化成合法 JSON 字符串再随请求下发，
	templateParam, err := sonic.Marshal(map[string]string{
		constants.UmengXiaomiTemplateKeyword: keywords[0],
	})
	if err != nil {
		logger.Errorf("umeng.getXiaomiNoticeProperties: failed to marshal xiaomi template_param: %v", err)
		return "", nil
	}

	return template.ChannelID, &XiaomiExtraProperties{
		TemplateID:    template.TemplateID,
		TemplateParam: string(templateParam),
	}
}

// PushByType 按推送类型同时下发安卓、iOS 与鸿蒙推送，任一端失败仅记录日志，不影响业务（尽力而为）。
// text 由调用方按推送类型拼装好传入；keywords 为模板参数（透传复用，不做字符串反解），例如成绩通知传 []string{courseName}
func PushByType(pushType, title, text string, keywords []string, ticker, tag, description, deeplink string) {
	if err := SendAndroidGroupcastWithGoApp(pushType, title, text, ticker, tag, description, deeplink, keywords); err != nil {
		logger.Error("umeng.PushByType: groupcast failed",
			zap.String("platform", platformAndroid),
			zap.String("push_type", pushType),
			zap.String("tag", tag),
			zap.Error(err),
		)
	}
	if err := SendIOSGroupcast(pushType, title, "", text, tag, description, deeplink); err != nil {
		logger.Error("umeng.PushByType: groupcast failed",
			zap.String("platform", platformIOS),
			zap.String("push_type", pushType),
			zap.String("tag", tag),
			zap.Error(err),
		)
	}
	if err := SendHarmonyGroupcast(pushType, title, text, tag, description, deeplink); err != nil {
		logger.Error("umeng.PushByType: groupcast failed",
			zap.String("platform", platformHarmony),
			zap.String("push_type", pushType),
			zap.String("tag", tag),
			zap.Error(err),
		)
	}
}

func SendAndroidGroupcastWithGoApp(pushType, title, text, ticker, tag, description, deeplink string, keywords []string) error {
	channelProperties := getChannelProperties(title, text)
	xiaomiChannelID, xiaomiExtraProperties := getXiaomiNoticeProperties(
		pushType,
		keywords,
		config.Vendors.XiaomiNotice,
	)
	if xiaomiChannelID != "" && xiaomiExtraProperties != nil {
		channelProperties.XiaoMiChannelID = xiaomiChannelID
		channelProperties.XiaoMiExtraProperties = xiaomiExtraProperties
	}

	message := AndroidGroupcastMessage{
		AppKey:    config.Umeng.Android.AppKey,
		Timestamp: fmt.Sprintf("%d", time.Now().Unix()),
		Type:      "groupcast",
		Filter: Filter{
			Where: Where{
				And: []map[string]string{
					{"tag": tag},
				},
			},
		},
		Payload: AndroidPayload{
			DisplayType: "notification",
			Body: AndroidBody{
				Title:       title,
				Text:        text,
				Ticker:      ticker,
				PlaySound:   "true",
				PlayVibrate: "true",
				PlayLights:  "true",
				AfterOpen:   "go_app",
			},
			Extra: map[string]string{
				"deeplink": deeplink,
			},
		},
		Policy: AndroidPolicy{
			ExpireTime:               time.Now().Add(constants.UmengMessageExpireTime).Format("2006-01-02 15:04:05"),
			NotificationClosedFilter: true,
		},
		Description:       description,
		Category:          1, // 系统消息
		ChannelProperties: channelProperties,
	}

	return sendGroupcast(platformAndroid, pushType, tag, config.Umeng.Android.AppMasterSecret, message)
}

// Android广播函数
func SendAndroidGroupcastWithUrl(title, text, ticker, url, tag, description string) error {
	message := AndroidGroupcastMessage{
		AppKey:    config.Umeng.Android.AppKey,
		Timestamp: fmt.Sprintf("%d", time.Now().Unix()),
		Type:      "groupcast",
		Filter: Filter{
			Where: Where{
				And: []map[string]string{
					{"tag": tag},
				},
			},
		},
		Payload: AndroidPayload{
			DisplayType: "notification",
			Body: AndroidBody{
				Title:       title,
				Text:        text,
				Ticker:      ticker,
				PlaySound:   "true",
				PlayVibrate: "true",
				PlayLights:  "true",
				AfterOpen:   "go_url",
				URL:         url,
			},
		},
		Policy: AndroidPolicy{
			ExpireTime:               time.Now().Add(constants.UmengMessageExpireTime).Format("2006-01-02 15:04:05"),
			NotificationClosedFilter: true,
		},
		Description:       description,
		Category:          1, // 系统消息
		ChannelProperties: getChannelProperties(title, text),
	}

	return sendGroupcast(platformAndroid, "", tag, config.Umeng.Android.AppMasterSecret, message)
}

// iOS广播函数
func SendIOSGroupcast(pushType, title, subtitle, body, tag, description, deeplink string) error {
	message := IOSGroupcastMessage{
		AppKey:    config.Umeng.IOS.AppKey,
		Timestamp: fmt.Sprintf("%d", time.Now().Unix()),
		Type:      "groupcast",
		Filter: Filter{
			Where: Where{
				And: []map[string]string{
					{"tag": tag},
				},
			},
		},
		Payload: IOSPayload{
			Aps: IOSAps{
				Alert: IOSAlert{
					Title:    title,
					Subtitle: subtitle,
					Body:     body,
				},
				Sound:             "default",
				InterruptionLevel: "active",
			},
			Deeplink: deeplink,
		},
		Policy: IOSPolicy{
			ExpireTime: time.Now().Add(constants.UmengMessageExpireTime).Format("2006-01-02 15:04:05"),
		},
		Description: description,
	}

	return sendGroupcast(platformIOS, pushType, tag, config.Umeng.IOS.AppMasterSecret, message)
}

// Harmony广播函数
func SendHarmonyGroupcast(pushType, title, text, tag, description, deeplink string) error {
	message := HarmonyGroupcastMessage{
		AppKey:    config.Umeng.Harmony.AppKey,
		Timestamp: fmt.Sprintf("%d", time.Now().Unix()),
		Type:      "groupcast",
		Filter: Filter{
			Where: Where{
				And: []map[string]string{
					{"tag": tag},
				},
			},
		},
		Payload: HarmonyPayload{
			DisplayType: "notification",
			Body: HarmonyBody{
				Title: title,
				Text:  text,
			},
			Extra: map[string]string{
				"deeplink": deeplink,
			},
		},
		Policy: HarmonyPolicy{
			ExpireTime: time.Now().Add(constants.UmengMessageExpireTime).Format("2006-01-02 15:04:05"),
		},
		Description: description,
		ChannelProperties: HarmonyChannelProperties{
			HarmonyChannelCategory: config.Vendors.Harmony.ChannelCategory,
		},
	}

	return sendGroupcast(platformHarmony, pushType, tag, config.Umeng.Harmony.AppMasterSecret, message)
}

// 通用广播发送逻辑
func sendGroupcast(platform, pushType, tag, appMasterSecret string, message interface{}) error {
	postBody, err := sonic.Marshal(message)
	if err != nil {
		return errno.Errorf(errno.InternalServiceErrorCode,
			"umeng.sendGroupcast: %s failed to marshal JSON, push_type=%s tag=%s: %v", platform, pushType, tag, err)
	}

	sign := generateSign("POST", constants.UmengURL, string(postBody), appMasterSecret)

	req, err := http.NewRequest("POST", constants.UmengURL+"?sign="+sign, bytes.NewBuffer(postBody))
	if err != nil {
		return errno.Errorf(errno.InternalServiceErrorCode,
			"umeng.sendGroupcast: %s failed to create request, push_type=%s tag=%s: %v", platform, pushType, tag, err)
	}
	req.Header.Set("Content-Type", "application/json")

	// dispatcher 串行发送，必须设置超时，否则单个挂起的请求会阻塞后续所有推送
	client := &http.Client{Timeout: constants.UmengRequestTimeout}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return errno.Errorf(errno.InternalServiceErrorCode,
			"umeng.sendGroupcast: %s failed to send request, push_type=%s tag=%s cost=%v: %v",
			platform, pushType, tag, time.Since(start), err)
	}
	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			logger.Warn("umeng.sendGroupcast: failed to close response body",
				zap.String("platform", platform),
				zap.String("push_type", pushType),
				zap.String("tag", tag),
				zap.Error(err),
			)
		}
	}(resp.Body)

	var response UmengResponse
	if err = sonic.ConfigDefault.NewDecoder(resp.Body).Decode(&response); err != nil {
		return errno.Errorf(errno.InternalServiceErrorCode,
			"umeng.sendGroupcast: %s failed to decode response, push_type=%s tag=%s http_status=%d cost=%v: %v",
			platform, pushType, tag, resp.StatusCode, time.Since(start), err)
	}
	cost := time.Since(start)

	if response.Ret != "SUCCESS" {
		return errno.Errorf(errno.InternalServiceErrorCode,
			"umeng.sendGroupcast: %s groupcast rejected, push_type=%s tag=%s http_status=%d cost=%v error_code=%s error_msg=%s",
			platform, pushType, tag, resp.StatusCode, cost, response.Data.ErrorCode, response.Data.ErrorMsg)
	}

	logger.Info("umeng.sendGroupcast: groupcast accepted",
		zap.String("platform", platform),
		zap.String("push_type", pushType),
		zap.String("tag", tag),
		zap.String("task_id", response.Data.TaskID),
		zap.String("msg_id", response.Data.MsgID),
		zap.Int("http_status", resp.StatusCode),
		zap.Duration("cost", cost),
	)
	return nil
}

// 生成MD5签名
func generateSign(method, url, postBody, appMasterSecret string) string {
	data := fmt.Sprintf("%s%s%s%s", method, url, postBody, appMasterSecret)
	hash := md5.Sum([]byte(data))
	return hex.EncodeToString(hash[:])
}
