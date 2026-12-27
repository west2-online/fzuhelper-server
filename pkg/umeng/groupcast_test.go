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
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/assert"

	"github.com/west2-online/fzuhelper-server/config"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
)

func TestPushByType(t *testing.T) {
	tests := []struct {
		name       string
		pushType   string
		androidErr error
		iosErr     error
		harmonyErr error
	}{
		{
			name:     "send to android, ios and harmony",
			pushType: constants.UmengPushTypeScore,
		},
		{
			name:       "ignore android, ios and harmony failures",
			pushType:   constants.UmengPushTypeExam,
			androidErr: assert.AnError,
			iosErr:     assert.AnError,
			harmonyErr: assert.AnError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var androidPushType string
			androidPatch := mockey.Mock(SendAndroidGroupcastWithGoApp).To(
				func(pushType, title, text, ticker, tag, description, deeplink string, keywords []string) error {
					androidPushType = pushType
					return tt.androidErr
				},
			).Build()
			defer androidPatch.UnPatch()

			var iosPushType string
			iosPatch := mockey.Mock(SendIOSGroupcast).To(
				func(pushType, title, subtitle, body, tag, description, deeplink string) error {
					iosPushType = pushType
					return tt.iosErr
				},
			).Build()
			defer iosPatch.UnPatch()

			var harmonyPushType string
			harmonyPatch := mockey.Mock(SendHarmonyGroupcast).To(
				func(pushType, title, text, tag, description, deeplink string) error {
					harmonyPushType = pushType
					return tt.harmonyErr
				},
			).Build()
			defer harmonyPatch.UnPatch()

			// PushByType 为尽力而为，三端失败仅记录日志，不应 panic
			PushByType(tt.pushType, "title", "text", []string{"text"}, "ticker", "tag", "description", "deeplink")

			assert.Equal(t, tt.pushType, androidPushType)
			assert.Equal(t, tt.pushType, iosPushType)
			assert.Equal(t, tt.pushType, harmonyPushType)
		})
	}
}

func TestHarmonyGroupcastMessageJSON(t *testing.T) {
	tests := []struct {
		name                string
		msg                 HarmonyGroupcastMessage
		wantTitle           string
		wantText            string
		wantDeeplink        string
		wantExpireTime      string
		wantChannelCategory string
		wantCategoryExists  bool
	}{
		{
			name: "embed all fields",
			msg: HarmonyGroupcastMessage{
				AppKey:    "harmony-appkey",
				Timestamp: "1750000000",
				Type:      "groupcast",
				Filter: Filter{
					Where: Where{
						And: []map[string]string{{"tag": "jwch-notice"}},
					},
				},
				Payload: HarmonyPayload{
					DisplayType: "notification",
					Body: HarmonyBody{
						Title: "教务处通知",
						Text:  "关于补考安排的通知",
					},
					Extra: map[string]string{"deeplink": "fzuhelper://office_notice"},
				},
				Policy:      HarmonyPolicy{ExpireTime: "2026-08-10 15:04:05"},
				Description: "教务处通知",
				ChannelProperties: HarmonyChannelProperties{
					HarmonyChannelCategory: "SERVICE",
				},
			},
			wantTitle:           "教务处通知",
			wantText:            "关于补考安排的通知",
			wantDeeplink:        "fzuhelper://office_notice",
			wantExpireTime:      "2026-08-10 15:04:05",
			wantChannelCategory: "SERVICE",
			wantCategoryExists:  true,
		},
		{
			name: "omit empty channel category",
			msg: HarmonyGroupcastMessage{
				AppKey:            "harmony-appkey",
				Timestamp:         "1750000000",
				Type:              "groupcast",
				Filter:            Filter{},
				Payload:           HarmonyPayload{DisplayType: "notification", Body: HarmonyBody{Title: "t", Text: "x"}},
				Policy:            HarmonyPolicy{},
				ChannelProperties: HarmonyChannelProperties{},
			},
			wantTitle: "t",
			wantText:  "x",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := sonic.Marshal(tt.msg)
			assert.NoError(t, err)

			var got map[string]any
			assert.NoError(t, sonic.Unmarshal(data, &got))

			assert.Equal(t, "harmony-appkey", got["appkey"])
			assert.Equal(t, "groupcast", got["type"])

			payload, ok := got["payload"].(map[string]any)
			assert.True(t, ok)
			assert.Equal(t, "notification", payload["display_type"])
			body, ok := payload["body"].(map[string]any)
			assert.True(t, ok)
			assert.Equal(t, tt.wantTitle, body["title"])
			assert.Equal(t, tt.wantText, body["text"])
			if tt.wantDeeplink != "" {
				extra, ok := payload["extra"].(map[string]any)
				assert.True(t, ok)
				assert.Equal(t, tt.wantDeeplink, extra["deeplink"])
			}

			policy, ok := got["policy"].(map[string]any)
			assert.True(t, ok)
			assert.Equal(t, tt.wantExpireTime, policy["expire_time"])

			channelProperties, ok := got["channel_properties"].(map[string]any)
			assert.True(t, ok)
			if tt.wantCategoryExists {
				assert.Equal(t, tt.wantChannelCategory, channelProperties["harmony_channel_category"])
			} else {
				_, exists := channelProperties["harmony_channel_category"]
				assert.False(t, exists)
			}
		})
	}
}

func TestGetXiaomiNoticeProperties(t *testing.T) {
	notice := config.XiaomiNotice{
		constants.UmengPushTypeScore: {
			ChannelID:  "score-channel",
			TemplateID: "P12395",
		},
		constants.UmengPushTypeExam: {
			ChannelID:  "exam-channel",
			TemplateID: "P12394",
		},
		constants.UmengPushTypeTeaching: {
			ChannelID:  "teaching-channel",
			TemplateID: "P12325",
		},
	}

	tests := []struct {
		name          string
		keywords      []string
		pushType      string
		wantChannelID string
		wantTemplate  string
		wantKeyword   string
	}{
		{
			name:          "score",
			keywords:      []string{"数据结构"},
			pushType:      constants.UmengPushTypeScore,
			wantChannelID: "score-channel",
			wantTemplate:  "P12395",
			wantKeyword:   "数据结构",
		},
		{
			name:          "exam",
			keywords:      []string{"数据结构"},
			pushType:      constants.UmengPushTypeExam,
			wantChannelID: "exam-channel",
			wantTemplate:  "P12394",
			wantKeyword:   "数据结构",
		},
		{
			name:          "teaching",
			keywords:      []string{"关于补考安排的通知"},
			pushType:      constants.UmengPushTypeTeaching,
			wantChannelID: "teaching-channel",
			wantTemplate:  "P12325",
			wantKeyword:   "关于补考安排的通知",
		},
		{
			name:     "unknown push type",
			pushType: "unknown",
		},
		{
			name:     "empty keywords fallback",
			pushType: constants.UmengPushTypeScore,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotChannelID, gotProperties := getXiaomiNoticeProperties(tt.pushType, tt.keywords, notice)
			if gotChannelID != tt.wantChannelID {
				t.Fatalf("channel ID = %q, want %q", gotChannelID, tt.wantChannelID)
			}
			if tt.wantTemplate == "" {
				if gotProperties != nil {
					t.Fatalf("properties = %+v, want nil", gotProperties)
				}
				return
			}
			if gotProperties == nil {
				t.Fatal("properties = nil, want configured Xiaomi properties")
			}
			if gotProperties.TemplateID != tt.wantTemplate {
				t.Errorf("template ID = %q, want %q", gotProperties.TemplateID, tt.wantTemplate)
			}
			wantParam := `{"keywords1":"` + tt.wantKeyword + `"}`
			if gotProperties.TemplateParam != wantParam {
				t.Errorf("template param = %q, want %q", gotProperties.TemplateParam, wantParam)
			}
		})
	}
}

func TestSendGroupcast(t *testing.T) {
	tests := []struct {
		name        string
		message     any
		doFn        func(*http.Client, *http.Request) (*http.Response, error)
		wantErrPart string
	}{
		{
			name:    "accepted",
			message: map[string]string{"type": "groupcast"},
			doFn: func(c *http.Client, _ *http.Request) (*http.Response, error) {
				assert.Equal(t, constants.UmengRequestTimeout, c.Timeout)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"ret":"SUCCESS","data":{"task_id":"task-1","msg_id":"msg-1"}}`)),
				}, nil
			},
		},
		{
			name:    "rejected by umeng",
			message: map[string]string{"type": "groupcast"},
			doFn: func(_ *http.Client, _ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusBadRequest,
					Body:       io.NopCloser(strings.NewReader(`{"ret":"FAIL","data":{"error_code":"2004","error_msg":"invalid sign"}}`)),
				}, nil
			},
			wantErrPart: "groupcast rejected",
		},
		{
			name:    "invalid json response",
			message: map[string]string{"type": "groupcast"},
			doFn: func(_ *http.Client, _ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusBadGateway,
					Body:       io.NopCloser(strings.NewReader("bad gateway")),
				}, nil
			},
			wantErrPart: "failed to decode response",
		},
		{
			name:    "http request failed",
			message: map[string]string{"type": "groupcast"},
			doFn: func(_ *http.Client, _ *http.Request) (*http.Response, error) {
				return nil, errors.New("timeout")
			},
			wantErrPart: "failed to send request",
		},
		{
			name:        "marshal json failed",
			message:     make(chan int),
			wantErrPart: "failed to marshal JSON",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.doFn != nil {
				patch := mockey.Mock((*http.Client).Do).To(tt.doFn).Build()
				defer patch.UnPatch()
			}

			err := sendGroupcast(platformAndroid, constants.UmengPushTypeScore, "tag-1", "secret", tt.message)
			if tt.wantErrPart == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.wantErrPart)
		})
	}
}

func TestSendGroupcastWrappers(t *testing.T) {
	oldUmeng, oldVendors := config.Umeng, config.Vendors
	t.Cleanup(func() {
		config.Umeng, config.Vendors = oldUmeng, oldVendors
	})
	umengVal := reflect.ValueOf(&config.Umeng).Elem()
	umengVal.Set(reflect.New(umengVal.Type().Elem()))
	vendorsVal := reflect.ValueOf(&config.Vendors).Elem()
	vendorsVal.Set(reflect.New(vendorsVal.Type().Elem()))

	var gotPlatforms []string
	var gotPushTypes []string
	var gotTags []string
	patch := mockey.Mock(sendGroupcast).To(func(platform, pushType, tag, _ string, _ any) error {
		gotPlatforms = append(gotPlatforms, platform)
		gotPushTypes = append(gotPushTypes, pushType)
		gotTags = append(gotTags, tag)
		return nil
	}).Build()
	defer patch.UnPatch()

	assert.NoError(t, SendAndroidGroupcastWithGoApp(constants.UmengPushTypeScore, "t", "x", "", "tag-a", "d", "dl", []string{"math"}))
	assert.NoError(t, SendAndroidGroupcastWithUrl("t", "x", "", "https://example.com", "tag-u", "d"))
	assert.NoError(t, SendIOSGroupcast(constants.UmengPushTypeExam, "t", "", "x", "tag-i", "d", "dl"))
	assert.NoError(t, SendHarmonyGroupcast(constants.UmengPushTypeTeaching, "t", "x", "tag-h", "d", "dl"))

	assert.Equal(t, []string{platformAndroid, platformAndroid, platformIOS, platformHarmony}, gotPlatforms)
	assert.Equal(t, []string{constants.UmengPushTypeScore, "", constants.UmengPushTypeExam, constants.UmengPushTypeTeaching}, gotPushTypes)
	assert.Equal(t, []string{"tag-a", "tag-u", "tag-i", "tag-h"}, gotTags)
}
