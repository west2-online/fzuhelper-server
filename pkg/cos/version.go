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
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/bytedance/sonic"

	"github.com/west2-online/fzuhelper-server/config"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/logger"
)

// JoinFileName 生成文件下载 url
func JoinFileName(fileName string) string {
	return strings.Join([]string{
		config.Cos.DownloadDomain, config.Cos.Path,
		fileName,
	}, "")
}

// URlUploadFile 上传文件到 COS
func URlUploadFile(file []byte, url string) error {
	key, err := keyFromURL(url)
	if err != nil {
		return err
	}
	_, err = GetClient().Object.Put(context.Background(), key, bytes.NewReader(file), nil)
	if err != nil {
		logger.Errorf("URlUploadFile: put %s failed: %v", key, err)
		return errno.UpcloudError
	}
	return nil
}

// URlGetFile 从 COS 下载文件
func URlGetFile(url string) (*[]byte, error) {
	key, err := keyFromURL(url)
	if err != nil {
		return nil, err
	}
	resp, err := GetClient().Object.Get(context.Background(), key, nil)
	if err != nil {
		logger.Errorf("URlGetFile: get %s failed: %v", key, err)
		return nil, errno.UpcloudError
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			logger.Warnf("URlGetFile: failed to close response body: %v", err)
		}
	}()

	file, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, errno.UpcloudError
	}
	return &file, nil
}

// GetPolicy 生成 COS PostObject 表单上传的 policy
func GetPolicy() (map[string]any, string) {
	start := time.Now().Unix()
	end := start + config.CosUpload.TokenTimeout
	keyTime := fmt.Sprintf("%d;%d", start, end)

	return map[string]any{
		"expiration": time.Unix(end, 0).UTC().Format("2006-01-02T15:04:05.000Z"),
		"conditions": []any{
			map[string]string{"bucket": config.CosUpload.Bucket},
			[]string{"starts-with", "$key", config.CosUpload.Path},
			map[string]string{"q-sign-algorithm": "sha1"},
			map[string]string{"q-ak": config.CosUpload.SecretID},
			map[string]string{"q-sign-time": keyTime},
		},
	}, keyTime
}

// SignStr 根据policy生成 COS PostObject 的 authorization 串
func SignStr(policy map[string]any, keyTime string) (string, string, error) {
	policyJSON, err := sonic.Marshal(policy)
	if err != nil {
		return "", "", fmt.Errorf("marshal COS upload policy: %w", err)
	}
	signKey := hmacSHA1Hex(config.CosUpload.SecretKey, keyTime)
	policyHash := sha1.Sum(policyJSON)
	signature := hmacSHA1Hex(signKey, hex.EncodeToString(policyHash[:]))

	authorization := strings.Join([]string{
		"q-sign-algorithm=sha1",
		"q-ak=" + config.CosUpload.SecretID,
		"q-key-time=" + keyTime,
		"q-sign-time=" + keyTime,
		"q-signature=" + signature,
	}, "&")
	return base64.StdEncoding.EncodeToString(policyJSON), authorization, nil
}

func hmacSHA1Hex(key, msg string) string {
	h := hmac.New(sha1.New, []byte(key))
	h.Write([]byte(msg))
	return hex.EncodeToString(h.Sum(nil))
}
