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

package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"

	"github.com/west2-online/fzuhelper-server/kitex_gen/common"
	"github.com/west2-online/fzuhelper-server/pkg/base"
	"github.com/west2-online/fzuhelper-server/pkg/db"
	"github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/db/toolbox"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
)

func TestGetMatchScore(t *testing.T) {
	type testCase struct {
		name        string
		config      *model.ToolboxConfig
		studentID   string
		platform    string
		version     int64
		expectScore int
	}

	testCases := []testCase{
		{
			name: "AllMatch",
			config: &model.ToolboxConfig{
				StudentID: new("102301001"),
				Platform:  new("android"),
				Version:   new(int64(1)),
			},
			studentID:   "102301001",
			platform:    "android",
			version:     2,
			expectScore: (1 << 25) | (1 << 1) | 1, // 学号匹配 + 版本匹配 + 平台匹配
		},
		{
			name: "StudentIDMatchOnly",
			config: &model.ToolboxConfig{
				StudentID: new("102301001"),
				Platform:  new("ios"),
			},
			studentID:   "102301001",
			platform:    "android",
			version:     1,
			expectScore: -1, // 平台不匹配
		},
		{
			name: "VersionAndPlatformMatch",
			config: &model.ToolboxConfig{
				Platform: new("android"),
				Version:  new(int64(1)),
			},
			studentID:   "102301002",
			platform:    "android",
			version:     2,
			expectScore: (1 << 1) | 1, // 版本匹配 + 平台匹配
		},
		{
			name: "OnlyVersionMatch",
			config: &model.ToolboxConfig{
				Platform: new("ios"),
				Version:  new(int64(1)),
			},
			platform:    "android",
			version:     2,
			expectScore: -1, // 平台不匹配
		},
		{
			name:        "NoConstraints",
			config:      &model.ToolboxConfig{},
			platform:    "android",
			version:     2,
			expectScore: 0, // 无任何限制的配置
		},
		{
			name: "VersionNotSatisfied",
			config: &model.ToolboxConfig{
				Platform: new("android"),
				Version:  new(int64(3)),
			},
			platform:    "android",
			version:     2,
			expectScore: -1, // 版本要求高于客户端版本
		},
		{
			name: "VersionExceedsMaxLimit",
			config: &model.ToolboxConfig{
				Platform: new("android"),
				Version:  new(int64(99999999)), // 超过 MaxVersionNumber (9999999)
			},
			platform:    "android",
			version:     100000000,
			expectScore: (MaxVersionNumber << 1) | 1, // 被限制到 MaxVersionNumber，然后计算匹配分数
		},
		{
			name: "MissingRequestDoesNotMatchRestrictedConfig",
			config: &model.ToolboxConfig{
				StudentID: new("102301001"),
			},
			expectScore: -1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			score := getMatchScore(tc.config, tc.studentID, tc.platform, tc.version)
			assert.Equal(t, tc.expectScore, score)
		})
	}
}

func TestGetToolboxConfig(t *testing.T) {
	type testCase struct {
		name         string
		req          *common.GetToolboxConfigRequest
		mockDBResult []*model.ToolboxConfig
		mockDBError  error
		expectResult []*model.ToolboxConfig
		expectError  string
	}

	// 辅助函数：创建工具配置
	newToolConfig := func(id, toolID int64, studentID, platform, name string, version int64) *model.ToolboxConfig {
		return &model.ToolboxConfig{
			Id:        id,
			ToolID:    toolID,
			Visible:   true,
			Name:      new(name),
			Icon:      new(fmt.Sprintf("icon%d.png", toolID)),
			Type:      new(fmt.Sprintf("type%d", toolID)),
			StudentID: new(studentID),
			Platform:  new(platform),
			Version:   new(version),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
	}

	// 测试数据集
	singleTool := []*model.ToolboxConfig{
		newToolConfig(1, 1, "102301001", "android", "Tool 1", 1),
	}

	multiTools := []*model.ToolboxConfig{
		newToolConfig(1, 1, "102301001", "android", "Tool 1 - StudentID", 1), // 学号匹配
		newToolConfig(2, 1, "", "android", "Tool 1 - Platform", 1),           // 只平台匹配
		newToolConfig(3, 2, "", "android", "Tool 2 - Version 1", 1),          // 版本1
		newToolConfig(4, 2, "", "android", "Tool 2 - Version 2", 2),          // 版本2
	}
	unrestrictedTool := newToolConfig(5, 3, "", "", "Tool 3 - Global", 0)
	unrestrictedTool.StudentID = nil
	unrestrictedTool.Platform = nil
	unrestrictedTool.Version = nil

	// Helper 函数
	stringPtr := func(s string) *string { return &s }
	int64Ptr := func(i int64) *int64 { return &i }

	testCases := []testCase{
		{
			name: "SuccessCaseWithOneTool",
			req: &common.GetToolboxConfigRequest{
				StudentId: stringPtr("102301001"),
				Platform:  stringPtr("android"),
				Version:   int64Ptr(1),
			},
			mockDBResult: singleTool,
			expectResult: singleTool,
		},
		{
			name: "DBGetError",
			req: &common.GetToolboxConfigRequest{
				StudentId: stringPtr("102301001"),
				Platform:  stringPtr("android"),
				Version:   int64Ptr(1),
			},
			mockDBError: assert.AnError,
			expectError: "assert.AnError",
		},
		{
			name: "MultipleToolsSelectBestMatch",
			req: &common.GetToolboxConfigRequest{
				StudentId: stringPtr("102301001"),
				Platform:  stringPtr("android"),
				Version:   int64Ptr(2),
			},
			mockDBResult: multiTools,
			expectResult: []*model.ToolboxConfig{multiTools[0], multiTools[3]},
		},
		{
			name:         "NoConstraintsConfig",
			req:          &common.GetToolboxConfigRequest{},
			mockDBResult: []*model.ToolboxConfig{unrestrictedTool},
			expectResult: []*model.ToolboxConfig{unrestrictedTool},
		},
		{
			name: "FilterNotMatchingConfigs",
			req: &common.GetToolboxConfigRequest{
				StudentId: stringPtr("102301002"),
				Platform:  stringPtr("ios"),
				Version:   int64Ptr(2),
			},

			mockDBResult: multiTools,
			expectResult: []*model.ToolboxConfig{},
		},
		{
			name: "EmptyConfigResult",
			req: &common.GetToolboxConfigRequest{
				StudentId: stringPtr("102301001"),
				Platform:  stringPtr("android"),
				Version:   int64Ptr(1),
			},
			mockDBResult: []*model.ToolboxConfig{},
			expectResult: []*model.ToolboxConfig{},
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockClientSet := &base.ClientSet{
				DBClient: new(db.Database),
			}

			// Mock DB GetToolboxConfigs
			mockey.Mock((*toolbox.DBToolbox).GetToolboxConfigs).Return(tc.mockDBResult, tc.mockDBError).Build()

			commonService := NewCommonService(context.Background(), mockClientSet, new(taskqueue.BaseTaskQueue))
			result, err := commonService.GetToolboxConfig(context.Background(), tc.req)

			if tc.expectError != "" {
				assert.ErrorContains(t, err, tc.expectError)
			} else {
				assert.Nil(t, err)
				assert.ElementsMatch(t, tc.expectResult, result)
			}
		})
	}
}
