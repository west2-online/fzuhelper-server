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

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"

	"github.com/west2-online/fzuhelper-server/config"
	loginmodel "github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/base"
	baseContext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/cache"
	academicCache "github.com/west2-online/fzuhelper-server/pkg/cache/academic"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/db"
	academicDB "github.com/west2-online/fzuhelper-server/pkg/db/academic"
	dbModel "github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
	"github.com/west2-online/fzuhelper-server/pkg/umeng"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
	"github.com/west2-online/jwch"
	"github.com/west2-online/yjsy"
)

// 测试初始化函数
func init() {
	// 初始化测试配置，这会读取config.example.yaml
	if err := config.InitForTest("academic"); err != nil {
		panic(fmt.Sprintf("Failed to initialize test config: %v", err))
	}
}

func TestAcademicService_GetScores(t *testing.T) {
	type testCase struct {
		name          string
		withLoginData bool
		cacheExist    bool
		cacheScores   []*jwch.Mark
		cacheGetErr   error
		jwchScores    []*jwch.Mark
		jwchGetErr    error
		expectResult  []*jwch.Mark
		expectError   string
	}

	cachedScores := []*jwch.Mark{
		{Name: "数据结构", Score: "90", Credits: "4.0", GPA: "3.9"},
		{Name: "计算机网络", Score: "85", Credits: "3.0", GPA: "3.6"},
	}
	remoteScores := []*jwch.Mark{
		{Name: "操作系统", Score: "88", Credits: "3.0", GPA: "3.7"},
	}

	testCases := []testCase{
		{
			name:          "should return error when user is not logged in",
			withLoginData: false,
			expectError:   "Get login data fail",
		},
		{
			name:          "should return scores from cache when cache exists",
			withLoginData: true,
			cacheExist:    true,
			cacheScores:   cachedScores,
			expectResult:  cachedScores,
		},
		{
			name:          "should return error when cache exists but cache retrieval fails",
			withLoginData: true,
			cacheExist:    true,
			cacheGetErr:   fmt.Errorf("redis connection failed"),
			expectError:   "Get scores info from redis error",
		},
		{
			name:          "should return scores from jwch when cache does not exist",
			withLoginData: true,
			cacheExist:    false,
			jwchScores:    remoteScores,
			expectResult:  remoteScores,
		},
		{
			name:          "should return error when cache does not exist and jwch service fails",
			withLoginData: true,
			cacheExist:    false,
			jwchGetErr:    fmt.Errorf("network connection failed"),
			expectError:   "Get scores info fail",
		},
	}

	testLoginData := &loginmodel.LoginData{
		Id:      "222200311",
		Cookies: "ASP.NET_SessionId=lzs1t42mpkml4ag2jrxvib4z",
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock((*cache.Cache).IsKeyExist).Return(tc.cacheExist).Build()
			mockey.Mock((*academicCache.CacheAcademic).GetScoresCache).Return(tc.cacheScores, tc.cacheGetErr).Build()
			mockey.Mock((*jwch.Student).GetMarks).Return(tc.jwchScores, tc.jwchGetErr).Build()
			mockey.Mock((*taskqueue.BaseTaskQueue).Add).Return().Build()
			mockey.Mock(umeng.SendAndroidGroupcastWithGoApp).Return(nil).Build()
			mockey.Mock(umeng.SendIOSGroupcast).Return(nil).Build()
			mockey.Mock(umeng.SendHarmonyGroupcast).Return(nil).Build()

			ctx := context.Background()
			if tc.withLoginData {
				ctx = baseContext.WithLoginData(ctx, testLoginData)
			}
			mockClientSet := &base.ClientSet{
				CacheClient: &cache.Cache{},
			}
			service := NewAcademicService(ctx, mockClientSet, &taskqueue.BaseTaskQueue{})

			result, err := service.GetScores(testLoginData)
			if tc.expectError != "" {
				assert.Nil(t, result)
				assert.ErrorContains(t, err, tc.expectError)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.expectResult, result)
		})
	}
}

func TestAcademicService_checkScoreChange(t *testing.T) {
	type testCase struct {
		name               string
		scores             []*jwch.Mark
		oldSha256          string
		sameSha256         bool
		getSha256Err       error
		createScoreErr     error
		oldScore           *dbModel.Score
		getScoreErr        error
		existingCourse     *dbModel.CourseOffering
		updateScoreErr     error
		enqueueFull        bool
		expectError        string
		expectCreateScore  bool
		expectUpdateScore  bool
		expectGetCourse    int
		expectCreateCourse int
		expectEnqueue      int
	}

	singleOldScore := &dbModel.Score{
		StuID:            "222200311",
		ScoresInfo:       `[{"name":"数据结构","score":"90","credits":"4.0","gpa":"3.9","semester":"2024-1","teacher":"张老师","electiveType":"必修"}]`,
		ScoresInfoSHA256: "old_sha256",
	}

	testCases := []testCase{
		{
			name: "should create new score record when student has no score history",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "90", Credits: "4.0", GPA: "3.9"},
			},
			expectCreateScore: true,
		},
		{
			name: "should update score record when scores have changed",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "95", Credits: "4.0", GPA: "4.0", Semester: "2024-1", Teacher: "张老师", ElectiveType: "必修"},
				{Name: "计算机网络", Score: "88", Credits: "3.0", GPA: "3.7", Semester: "2024-1", Teacher: "李老师", ElectiveType: "必修"},
				{Name: "软件工程", Score: "92", Credits: "3.5", GPA: "4.0", Semester: "2024-1", Teacher: "王老师", ElectiveType: "选修"},
			},
			oldSha256: "old_sha256",
			oldScore: &dbModel.Score{
				StuID: "222200311",
				ScoresInfo: `[{"name":"数据结构","score":"90","credits":"4.0","gpa":"3.9","semester":"2024-1","teacher":"张老师","electiveType":"必修"},
				{"name":"计算机网络","score":"85","credits":"3.0","gpa":"3.6","semester":"2024-1","teacher":"李老师","electiveType":"必修"},
				{"name":"软件工程","score":"92","credits":"3.5","gpa":"4.0","semester":"2024-1","teacher":"王老师","electiveType":"选修"}]`,
				ScoresInfoSHA256: "old_sha256",
			},
			expectUpdateScore:  true,
			expectGetCourse:    2,
			expectCreateCourse: 2,
			expectEnqueue:      2,
		},
		{
			name: "should not send notification when course notification already sent",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "95", Credits: "4.0", GPA: "4.0", Semester: "2024-1", Teacher: "张老师", ElectiveType: "必修"},
			},
			oldSha256: "old_sha256",
			oldScore:  singleOldScore,
			existingCourse: &dbModel.CourseOffering{
				Name:         "数据结构",
				Term:         "2024-1",
				Teacher:      "张老师",
				ElectiveType: "必修",
				CourseHash:   "test_hash",
			},
			expectUpdateScore: true,
			expectGetCourse:   1,
		},
		{
			name: "should do nothing when scores have not changed",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "90", Credits: "4.0", GPA: "3.9"},
			},
			sameSha256: true,
		},
		{
			name: "should return error when GetScoreSha256ByStuId fails",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "90", Credits: "4.0", GPA: "3.9"},
			},
			getSha256Err: fmt.Errorf("database connection failed"),
			expectError:  "database connection failed",
		},
		{
			name: "should return error when CreateUserScore fails",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "90", Credits: "4.0", GPA: "3.9"},
			},
			createScoreErr:    fmt.Errorf("insert failed"),
			expectCreateScore: true,
			expectError:       "insert failed",
		},
		{
			name: "should return error when handleScoreChange fails",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "95", Credits: "4.0", GPA: "4.0", Semester: "2024-1", Teacher: "张老师", ElectiveType: "必修"},
			},
			oldSha256:   "old_sha256",
			getScoreErr: fmt.Errorf("query failed"),
			expectError: "query failed",
		},
		{
			name: "should return error when UpdateUserScores fails",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "95", Credits: "4.0", GPA: "4.0", Semester: "2024-1", Teacher: "张老师", ElectiveType: "必修"},
			},
			oldSha256:          "old_sha256",
			oldScore:           singleOldScore,
			updateScoreErr:     fmt.Errorf("update failed"),
			expectUpdateScore:  true,
			expectGetCourse:    1,
			expectCreateCourse: 1,
			expectEnqueue:      1,
			expectError:        "update failed",
		},
		{
			name: "should continue when umeng async queue is full",
			scores: []*jwch.Mark{
				{Name: "数据结构", Score: "95", Credits: "4.0", GPA: "4.0", Semester: "2024-1", Teacher: "张老师", ElectiveType: "必修"},
			},
			oldSha256:          "old_sha256",
			oldScore:           singleOldScore,
			enqueueFull:        true,
			expectUpdateScore:  true,
			expectGetCourse:    1,
			expectCreateCourse: 1,
			expectEnqueue:      1,
		},
	}

	for _, skippedScore := range []string{"录入中", "成绩只录一遍", "免修", "缺考"} {
		testCases = append(testCases, testCase{
			name: fmt.Sprintf("should skip notification and course offering when new score is %s", skippedScore),
			scores: []*jwch.Mark{
				{Name: "大学英语", Score: skippedScore, Credits: "2.0", GPA: "0", Semester: "2024-1", Teacher: "张老师", ElectiveType: "必修"},
			},
			oldSha256: "old_sha256",
			oldScore: &dbModel.Score{
				StuID:            "222200311",
				ScoresInfo:       `[{"name":"大学英语","score":"90","credits":"2.0","gpa":"0","semester":"2024-1","teacher":"张老师","electiveType":"必修"}]`,
				ScoresInfoSHA256: "old_sha256",
			},
			expectUpdateScore: true,
		})
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			oldSha256 := tc.oldSha256
			if tc.sameSha256 {
				encoded, err := utils.JSONEncode(tc.scores)
				assert.NoError(t, err)
				oldSha256 = utils.SHA256(encoded)
			}

			createScoreCalled := false
			updateScoreCalled := false
			getCourseCount := 0
			createCourseCount := 0
			enqueueCount := 0

			mockey.Mock((*academicDB.DBAcademic).GetScoreSha256ByStuId).Return(oldSha256, tc.getSha256Err).Build()
			mockey.Mock((*academicDB.DBAcademic).CreateUserScore).To(
				func(_ context.Context, score *dbModel.Score) (*dbModel.Score, error) {
					createScoreCalled = true
					return score, tc.createScoreErr
				},
			).Build()
			mockey.Mock((*academicDB.DBAcademic).GetScoreByStuId).Return(tc.oldScore, tc.getScoreErr).Build()
			mockey.Mock((*academicDB.DBAcademic).GetCourseByHash).To(
				func(_ context.Context, _ string) (*dbModel.CourseOffering, error) {
					getCourseCount++
					return tc.existingCourse, nil
				},
			).Build()
			mockey.Mock((*academicDB.DBAcademic).CreateCourseOffering).To(
				func(_ context.Context, offering *dbModel.CourseOffering) (*dbModel.CourseOffering, error) {
					createCourseCount++
					return offering, nil
				},
			).Build()
			mockey.Mock((*academicDB.DBAcademic).UpdateUserScores).To(
				func(_ context.Context, _ *dbModel.Score) error {
					updateScoreCalled = true
					return tc.updateScoreErr
				},
			).Build()
			mockey.Mock(umeng.EnqueueAsync).To(func(_ func() error) bool {
				enqueueCount++
				return !tc.enqueueFull
			}).Build()

			service := NewAcademicService(context.Background(), &base.ClientSet{DBClient: &db.Database{}}, &taskqueue.BaseTaskQueue{})
			err := service.checkScoreChange("222200311", tc.scores)

			if tc.expectError != "" {
				assert.ErrorContains(t, err, tc.expectError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.expectCreateScore, createScoreCalled)
			assert.Equal(t, tc.expectUpdateScore, updateScoreCalled)
			assert.Equal(t, tc.expectGetCourse, getCourseCount)
			assert.Equal(t, tc.expectCreateCourse, createCourseCount)
			assert.Equal(t, tc.expectEnqueue, enqueueCount)
		})
	}
}

func TestAcademicService_sendNotifications(t *testing.T) {
	type testCase struct {
		name       string
		courseName string
		tag        string
	}

	testCases := []testCase{
		{
			name:       "send to android, ios and harmony",
			courseName: "数据结构",
			tag:        "abcdefghijklmnopqrstuvwxyz123456",
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			called := false
			mockey.Mock(umeng.PushByType).To(
				func(pushType, title, text string, keywords []string, ticker, tag, description, deeplink string) {
					called = true
					assert.Equal(t, constants.UmengPushTypeScore, pushType)
					assert.Equal(t, "成绩更新啦", title)
					assert.Equal(t, tc.courseName+"成绩已更新", text)
					assert.Equal(t, []string{tc.courseName}, keywords)
					assert.Equal(t, tc.tag, tag)
					assert.Equal(t, constants.UmengGradeDeeplink, deeplink)
				},
			).Build()

			service := NewAcademicService(context.Background(), &base.ClientSet{}, &taskqueue.BaseTaskQueue{})
			service.sendNotifications(tc.courseName, tc.tag)
			assert.True(t, called)
		})
	}
}

func TestAcademicService_GetScoresYjsy(t *testing.T) {
	type testCase struct {
		name         string
		cacheExist   bool
		cacheScores  []*yjsy.Mark
		cacheGetErr  error
		yjsyScores   []*yjsy.Mark
		yjsyGetErr   error
		expectResult []*yjsy.Mark
		expectError  string
	}

	mockYjsyScores := []*yjsy.Mark{
		{
			Name:         "高等数学",
			Score:        "95",
			Credits:      "4.0",
			GPA:          "4.0",
			ExamType:     "正常考试",
			ElectiveType: "必修",
		},
	}

	testCases := []testCase{
		{
			name:         "should return scores from cache when cache exists",
			cacheExist:   true,
			cacheScores:  mockYjsyScores,
			expectResult: mockYjsyScores,
		},
		{
			name:        "should return error when cache exists but cache retrieval fails",
			cacheExist:  true,
			cacheGetErr: fmt.Errorf("cache error"),
			expectError: "cache error",
		},
		{
			name:         "should return scores from yjsy when cache does not exist",
			cacheExist:   false,
			yjsyScores:   mockYjsyScores,
			expectResult: mockYjsyScores,
		},
		{
			name:        "should return error when cache does not exist and yjsy service fails",
			cacheExist:  false,
			yjsyGetErr:  fmt.Errorf("yjsy service error"),
			expectError: "Get scores info fail",
		},
	}

	loginData := &loginmodel.LoginData{
		Id:      "202212345678",
		Cookies: "test_cookie",
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock((*cache.Cache).IsKeyExist).Return(tc.cacheExist).Build()
			mockey.Mock((*academicCache.CacheAcademic).GetScoresCacheYjsy).Return(tc.cacheScores, tc.cacheGetErr).Build()
			mockey.Mock((*yjsy.Student).WithLoginData).Return(yjsy.NewStudent()).Build()
			mockey.Mock((*yjsy.Student).GetMarks).Return(tc.yjsyScores, tc.yjsyGetErr).Build()
			mockey.Mock((*taskqueue.BaseTaskQueue).Add).Return().Build()

			service := NewAcademicService(context.Background(), &base.ClientSet{CacheClient: &cache.Cache{}}, &taskqueue.BaseTaskQueue{})
			scores, err := service.GetScoresYjsy(loginData)

			if tc.expectError != "" {
				assert.Nil(t, scores)
				assert.ErrorContains(t, err, tc.expectError)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.expectResult, scores)
		})
	}
}
