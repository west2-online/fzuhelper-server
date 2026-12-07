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

package cos

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	tencentyun "github.com/tencentyun/cos-go-sdk-v5"

	"github.com/west2-online/fzuhelper-server/config"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
)

func TestJoinFileName(t *testing.T) {
	if err := config.InitForTest("version"); err != nil {
		t.Fatalf("TestJoinFileName: init config failed: %v", err)
	}

	result := JoinFileName("version.json")
	assert.Equal(t, config.Cos.DownloadDomain+config.Cos.Path+"version.json", result)
}

func TestURlGetFile(t *testing.T) {
	setupCosConfig(t, "version")
	const fileURL = "https://download.w2fzu.com/statistic/version.json"

	defer mockey.UnPatchAll()
	mockey.PatchConvey("GetSuccess", t, func() {
		var gotKey string
		mockey.Mock((*tencentyun.ObjectService).Get).To(
			func(_ context.Context, name string, _ *tencentyun.ObjectGetOptions, _ ...string) (*tencentyun.Response, error) {
				gotKey = name
				return &tencentyun.Response{Response: &http.Response{
					Body: io.NopCloser(strings.NewReader("file-content")),
				}}, nil
			},
		).Build()

		file, err := URlGetFile(fileURL)
		assert.Nil(t, err)
		// key 应从 URL 解析且不带前导 '/'
		assert.Equal(t, "statistic/version.json", gotKey)
		assert.Equal(t, "file-content", string(*file))
	})

	mockey.PatchConvey("GetError", t, func() {
		mockey.Mock((*tencentyun.ObjectService).Get).Return(nil, assert.AnError).Build()

		file, err := URlGetFile(fileURL)
		assert.Equal(t, errno.UpcloudError, err)
		assert.Nil(t, file)
	})
}

func TestURlUploadFile(t *testing.T) {
	setupCosConfig(t, "version")
	const fileURL = "https://download.w2fzu.com/statistic/version.json"

	defer mockey.UnPatchAll()
	mockey.PatchConvey("PutSuccess", t, func() {
		var (
			gotKey  string
			gotBody string
		)
		mockey.Mock((*tencentyun.ObjectService).Put).To(
			func(_ context.Context, name string, r io.Reader, _ *tencentyun.ObjectPutOptions) (*tencentyun.Response, error) {
				gotKey = name
				body, _ := io.ReadAll(r)
				gotBody = string(body)
				return nil, nil
			},
		).Build()

		err := URlUploadFile([]byte("upload-content"), fileURL)
		assert.Nil(t, err)
		assert.Equal(t, "statistic/version.json", gotKey)
		assert.Equal(t, "upload-content", gotBody)
	})

	mockey.PatchConvey("PutError", t, func() {
		mockey.Mock((*tencentyun.ObjectService).Put).Return(nil, assert.AnError).Build()

		err := URlUploadFile([]byte("upload-content"), fileURL)
		assert.Equal(t, errno.UpcloudError, err)
	})
}

func TestGetPolicy(t *testing.T) {
	if err := config.InitForTest("version"); err != nil {
		t.Fatalf("TestGetPolicy: init config failed: %v", err)
	}

	policy, keyTime := GetPolicy()
	assert.NotContains(t, policy, "region")
	assert.Equal(t, []any{
		map[string]string{"bucket": config.CosUpload.Bucket},
		[]string{"starts-with", "$key", config.CosUpload.Path},
		map[string]string{"q-sign-algorithm": "sha1"},
		map[string]string{"q-ak": config.CosUpload.SecretID},
		map[string]string{"q-sign-time": keyTime},
	}, policy["conditions"])

	segments := strings.Split(keyTime, ";")
	assert.Len(t, segments, 2)
	start, err := strconv.ParseInt(segments[0], 10, 64)
	assert.Nil(t, err)
	end, err := strconv.ParseInt(segments[1], 10, 64)
	assert.Nil(t, err)
	assert.Equal(t, config.CosUpload.TokenTimeout, end-start)
}

func TestSignStr(t *testing.T) {
	if err := config.InitForTest("version"); err != nil {
		t.Fatalf("TestSignStr: init config failed: %v", err)
	}

	const testSecretID = "AKIDtest"
	const testSecretKey = "test-key"
	config.CosUpload.SecretID = testSecretID
	config.CosUpload.SecretKey = testSecretKey
	defer func() {
		config.CosUpload.SecretID = ""
		config.CosUpload.SecretKey = ""
	}()

	const keyTime = "1700000000;1700001800"
	policy := map[string]any{
		"conditions": []any{
			[]string{"starts-with", "$key", "apk/"},
			map[string]string{"q-sign-time": keyTime},
		},
	}
	const policyJSON = `{"conditions":[["starts-with","$key","apk/"],{"q-sign-time":"1700000000;1700001800"}]}`
	encoded, auth, err := SignStr(policy, keyTime)
	if !assert.NoError(t, err) {
		return
	}
	assert.Equal(t, base64.StdEncoding.EncodeToString([]byte(policyJSON)), encoded)

	// 解析 authorization 串
	fields := make(map[string]string)
	for _, kv := range strings.Split(auth, "&") {
		parts := strings.SplitN(kv, "=", 2)
		assert.Len(t, parts, 2)
		fields[parts[0]] = parts[1]
	}
	assert.Equal(t, "sha1", fields["q-sign-algorithm"])
	assert.Equal(t, testSecretID, fields["q-ak"])

	// 签名的 key-time 必须与 policy 中的 q-sign-time 一致,否则 COS 会拒绝
	assert.Equal(t, keyTime, fields["q-sign-time"])
	assert.Equal(t, keyTime, fields["q-key-time"])
	assert.Equal(t, "c7bebd119c4da2bed797a17da3efd855dbb9c3f9", fields["q-signature"])
}
