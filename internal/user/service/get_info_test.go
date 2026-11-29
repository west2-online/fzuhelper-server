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
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/west2-online/fzuhelper-server/pkg/base"
	"github.com/west2-online/fzuhelper-server/pkg/cache"
	"github.com/west2-online/fzuhelper-server/pkg/cache/user"
	"github.com/west2-online/fzuhelper-server/pkg/db"
	dbmodel "github.com/west2-online/fzuhelper-server/pkg/db/model"
	userDB "github.com/west2-online/fzuhelper-server/pkg/db/user"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
	"github.com/west2-online/jwch"
	"github.com/west2-online/yjsy"
)

func TestGetUserInfo(t *testing.T) {
	// 测试案例使用的结构体
	type testCase struct {
		name string
		// 原有字段
		expectInfo        *dbmodel.Student
		expectJwch        *jwch.StudentDetail
		expectExist       bool
		mockError         error
		mockDBCreateError error
		mockJwchError     error
		expectError       string

		// 新增字段：用于控制缓存的场景
		cacheExist    bool             // 是否在 Redis 中存在这个 Key
		cacheGetError error            // 获取缓存时是否模拟报错
		cacheStudent  *dbmodel.Student // 如果缓存命中时，要返回的缓存结果
	}

	// 构造一个 dbmodel.Student 作为测试中的“数据库期望返回”
	info := &dbmodel.Student{
		StuId:    "102301000",
		Name:     "testName",
		Sex:      "sex",
		Birthday: "1970-01-01",
		College:  "计算机与大数据学院",
		Grade:    2023,
		Major:    "计算机类",
	}

	// jwch 返回的 StudentDetail
	stuDetail := &jwch.StudentDetail{
		Name:     info.Name,
		Sex:      info.Sex,
		Birthday: info.Birthday,
		College:  info.College,
		Grade:    strconv.FormatInt(info.Grade, 10),
		Major:    info.Major,
	}

	//// 用来表示从 Cache 拿到的数据，这里演示一下不同字段值
	cacheStu := &dbmodel.Student{
		StuId:    info.StuId,
		Name:     "cacheName",
		Sex:      "cacheSex",
		Birthday: "1970-02-02",
		College:  "Another College",
		Grade:    2021,
		Major:    "Cache Major",
	}

	testCases := []testCase{
		{
			name:        "db exist success (no cache)",
			expectExist: true,
			expectInfo:  info,
			mockError:   nil,
		},
		{
			name:        "db not exist success, jwch success, create db success",
			expectExist: false,
			expectInfo:  info,
			expectJwch:  stuDetail,
			mockError:   nil,
		},
		{
			name:          "jwch error",
			expectExist:   false,
			expectInfo:    info,
			expectJwch:    stuDetail,
			mockJwchError: errno.InternalServiceError,
			expectError:   errno.InternalServiceError.ErrorMsg,
		},
		{
			name:              "db create error",
			expectExist:       false,
			expectInfo:        info,
			expectJwch:        stuDetail,
			mockDBCreateError: gorm.ErrInvalidData,
			expectError:       "service.GetUserInfo:",
		},
		{
			name:        "db error",
			expectExist: false,
			expectInfo:  info,
			expectJwch:  stuDetail,
			mockError:   gorm.ErrInvalidData,
			expectError: "service.GetUserInfo:",
		},
		//// ------------------- 以下为缓存相关测试场景示例 -------------------
		{
			name:          "cache exist success",
			cacheExist:    true, // 缓存里已存在
			cacheGetError: nil,  // 获取缓存不报错
			cacheStudent:  cacheStu,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			// 初始化
			mockClientSet := &base.ClientSet{
				SFClient:    new(utils.Snowflake),
				DBClient:    new(db.Database),
				CacheClient: new(cache.Cache),
			}
			userService := NewUserService(context.Background(), "", nil, mockClientSet, new(taskqueue.BaseTaskQueue))

			// Mock Cache 方法
			mockey.Mock((*user.CacheUser).SetStuInfoCache).Return(nil).Build()
			mockey.Mock((*taskqueue.BaseTaskQueue).Add).To(func(btq *taskqueue.BaseTaskQueue, key string, task taskqueue.QueueTask) {
				_ = task.Execute()
			}).Build()
			mockey.Mock((*cache.Cache).IsKeyExist).Return(tc.cacheExist).Build()

			mockey.Mock(time.Time.After).Return(true).Build()

			// 如果缓存存在，则 Mock GetStuInfoCache
			if tc.cacheExist {
				mockey.Mock((*user.CacheUser).GetStuInfoCache).Return(tc.cacheStudent, tc.cacheGetError).Build()
			} else {
				// 如果缓存不存在，一般不会去调 GetStuInfoCache
				// 也可以不 Mock，或 Mock 一个默认返回
				mockey.Mock((*user.CacheUser).GetStuInfoCache).Return(nil, fmt.Errorf("should not be called if cache doesn't exist")).Build()
			}

			// Mock DB 方法
			mockey.Mock((*userDB.DBUser).GetStudentById).Return(tc.expectExist, tc.expectInfo, tc.mockError).Build()
			mockey.Mock((*userDB.DBUser).CreateStudent).Return(tc.mockDBCreateError).Build()
			mockey.Mock((*userDB.DBUser).UpdateStudent).Return(nil).Build()

			// Mock JWCH
			mockey.Mock((*jwch.Student).WithLoginData).Return(jwch.NewStudent()).Build()
			mockey.Mock((*jwch.Student).GetInfo).Return(tc.expectJwch, tc.mockJwchError).Build()

			// 开始测试
			stuInfo, err := userService.GetUserInfo(info.StuId)

			// 判断是否期望报错
			if tc.expectError != "" {
				assert.Nil(t, stuInfo, "stuInfo should be nil on error")
				assert.Error(t, err, "error should not be nil")
				assert.ErrorContains(t, err, tc.expectError)
			} else {
				assert.NoError(t, err, "should be no error")
				assert.NotNil(t, stuInfo, "student info should not be nil on success")
				// 如果缓存存在且拿取缓存成功，期望直接返回缓存数据（看你实际业务需要）
				if tc.cacheExist && tc.cacheGetError == nil {
					assert.Equal(t, tc.cacheStudent.StuId, stuInfo.StuId)
					assert.Equal(t, tc.cacheStudent.Sex, stuInfo.Sex)
					assert.Equal(t, tc.cacheStudent.College, stuInfo.College)
				} else {
					// 否则说明是走 DB 或 JWCH 流程
					assert.Equal(t, tc.expectInfo.StuId, stuInfo.StuId)
					assert.Equal(t, tc.expectInfo.Sex, stuInfo.Sex)
				}
			}
		})
	}
}

func TestGetUserInfoYjsy(t *testing.T) {
	// 测试案例使用的结构体
	type testCase struct {
		name string
		// 原有字段
		expectInfo        *dbmodel.Student
		expectYjsy        *yjsy.StudentDetail
		expectExist       bool
		mockError         error
		mockDBCreateError error
		mockYjsyError     error
		expectError       string

		// 新增字段：用于控制缓存的场景
		cacheExist    bool             // 是否在 Redis 中存在这个 Key
		cacheGetError error            // 获取缓存时是否模拟报错
		cacheStudent  *dbmodel.Student // 如果缓存命中时，要返回的缓存结果
	}

	// 构造一个 dbmodel.Student 作为测试中的"数据库期望返回"
	info := &dbmodel.Student{
		StuId:    "102301000",
		Name:     "testName",
		Sex:      "sex",
		Birthday: "1970-01-01",
		College:  "计算机与大数据学院",
		Grade:    2023,
		Major:    "计算机类",
	}

	// yjsy 返回的 StudentDetail
	stuInfo := &yjsy.StudentDetail{
		Name:     info.Name,
		Sex:      info.Sex,
		Birthday: info.Birthday,
		College:  info.College,
		Grade:    strconv.FormatInt(info.Grade, 10),
		Major:    info.Major,
	}

	// 用来表示从 Cache 拿到的数据
	cacheStu := &dbmodel.Student{
		StuId:    info.StuId,
		Name:     "cacheName",
		Sex:      "cacheSex",
		Birthday: "1970-02-02",
		College:  "Another College",
		Grade:    2021,
		Major:    "Cache Major",
	}

	testCases := []testCase{
		{
			name:        "db exist success (no cache)",
			expectExist: true,
			expectInfo:  info,
			mockError:   nil,
		},
		{
			name:        "db not exist success, yjsy success, create db success",
			expectExist: false,
			expectInfo:  info,
			expectYjsy:  stuInfo,
			mockError:   nil,
		},
		{
			name:          "yjsy error",
			expectExist:   false,
			expectError:   errno.InternalServiceError.ErrorMsg,
			expectInfo:    info,
			expectYjsy:    stuInfo,
			mockYjsyError: errno.InternalServiceError,
		},
		{
			name:              "db create error",
			expectExist:       false,
			expectError:       "service.GetUserInfo:",
			expectInfo:        info,
			expectYjsy:        stuInfo,
			mockDBCreateError: gorm.ErrInvalidData,
		},
		{
			name:        "db error",
			expectExist: false,
			expectError: "service.GetUserInfo:",
			expectInfo:  info,
			expectYjsy:  stuInfo,
			mockError:   gorm.ErrInvalidData,
		},
		{
			name:          "cache exist success",
			cacheExist:    true, // 缓存里已存在
			cacheGetError: nil,  // 获取缓存不报错
			cacheStudent:  cacheStu,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			// 初始化
			mockClientSet := &base.ClientSet{
				SFClient:    new(utils.Snowflake),
				DBClient:    new(db.Database),
				CacheClient: new(cache.Cache),
			}
			userService := NewUserService(context.Background(), "", nil, mockClientSet, new(taskqueue.BaseTaskQueue))

			// Mock Cache 方法
			mockey.Mock((*user.CacheUser).SetStuInfoCache).Return(nil).Build()
			mockey.Mock((*taskqueue.BaseTaskQueue).Add).To(func(btq *taskqueue.BaseTaskQueue, key string, task taskqueue.QueueTask) {
				_ = task.Execute()
			}).Build()
			mockey.Mock((*cache.Cache).IsKeyExist).Return(tc.cacheExist).Build()

			mockey.Mock(time.Time.After).Return(true).Build()

			// 如果缓存存在，则 Mock GetStuInfoCache
			if tc.cacheExist {
				mockey.Mock((*user.CacheUser).GetStuInfoCache).Return(tc.cacheStudent, tc.cacheGetError).Build()
			} else {
				// 如果缓存不存在，一般不会去调 GetStuInfoCache
				mockey.Mock((*user.CacheUser).GetStuInfoCache).Return(nil, fmt.Errorf("should not be called if cache doesn't exist")).Build()
			}

			// Mock DB 方法
			mockey.Mock((*userDB.DBUser).GetStudentById).Return(tc.expectExist, tc.expectInfo, tc.mockError).Build()
			mockey.Mock((*userDB.DBUser).CreateStudent).Return(tc.mockDBCreateError).Build()
			mockey.Mock((*userDB.DBUser).UpdateStudent).Return(nil).Build()

			// Mock YJSY
			mockey.Mock((*yjsy.Student).WithLoginData).Return(yjsy.NewStudent()).Build()
			mockey.Mock((*yjsy.Student).GetStudentInfo).Return(tc.expectYjsy, tc.mockYjsyError).Build()

			// 开始测试
			stuInfo, err := userService.GetUserInfoYjsy(info.StuId)

			// 判断是否期望报错
			if tc.expectError != "" {
				assert.Nil(t, stuInfo, "stuInfo should be nil on error")
				assert.Error(t, err, "error should not be nil")
				assert.ErrorContains(t, err, tc.expectError)
			} else {
				assert.NoError(t, err, "should be no error")
				assert.NotNil(t, stuInfo, "student info should not be nil on success")
				// 如果缓存存在且拿取缓存成功，期望直接返回缓存数据
				if tc.cacheExist && tc.cacheGetError == nil {
					assert.Equal(t, tc.cacheStudent.StuId, stuInfo.StuId)
					assert.Equal(t, tc.cacheStudent.Sex, stuInfo.Sex)
					assert.Equal(t, tc.cacheStudent.College, stuInfo.College)
				} else {
					// 否则说明是走 DB 或 YJSY 流程
					assert.Equal(t, tc.expectInfo.StuId, stuInfo.StuId)
					assert.Equal(t, tc.expectInfo.Sex, stuInfo.Sex)
				}
			}
		})
	}
}

func TestAccountDeletionAdmin(t *testing.T) {
	svc := &UserService{ctx: t.Context(), db: &db.Database{User: new(userDB.DBUser)}}
	mockey.PatchConvey("both management operations require the admin secret", t, func() {
		mockey.Mock(utils.CheckPwd).Return(false).Build()
		_, _, err := svc.ListAccountDeletionRequests("wrong", "", 1, 20)
		require.ErrorIs(t, err, errno.AuthInvalid)
		require.ErrorIs(t, svc.CompleteAccountDeletion("wrong", 1), errno.AuthInvalid)
	})
	mockey.PatchConvey("pagination and validation", t, func() {
		mockey.Mock(utils.CheckPwd).Return(true).Build()
		var offsets, limits []int
		mockey.Mock((*userDB.DBUser).ListAccountDeletionRequests).To(func(
			_ *userDB.DBUser, _ context.Context, status string, offset, limit int,
		) ([]dbmodel.AccountDeletionRequest, int64, error) {
			require.Equal(t, dbmodel.DeletionPending, status)
			offsets = append(offsets, offset)
			limits = append(limits, limit)
			return nil, 0, nil
		}).Build()
		_, _, err := svc.ListAccountDeletionRequests("admin", dbmodel.DeletionPending, 0, 0)
		require.NoError(t, err)
		_, _, err = svc.ListAccountDeletionRequests("admin", dbmodel.DeletionPending, 3, 150)
		require.NoError(t, err)
		require.Equal(t, []int{0, 200}, offsets)
		require.Equal(t, []int{20, 100}, limits)
		_, _, err = svc.ListAccountDeletionRequests("admin", "invalid", 1, 20)
		require.Error(t, err)
		_, _, err = svc.ListAccountDeletionRequests("admin", "", math.MaxInt64, 100)
		require.Error(t, err)
		require.Error(t, svc.CompleteAccountDeletion("admin", 0))
	})
}
