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

package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/config"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/cloudwego/hertz/pkg/route"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	userapi "github.com/west2-online/fzuhelper-server/api/handler/api"
	"github.com/west2-online/fzuhelper-server/api/mw"
	apirouter "github.com/west2-online/fzuhelper-server/api/router/api"
	"github.com/west2-online/fzuhelper-server/api/rpc"
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/kitex_gen/user"
	metainfocontext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
	"github.com/west2-online/jwch"
	jwchErrno "github.com/west2-online/jwch/errno"
	"github.com/west2-online/yjsy"
	yjsyErrno "github.com/west2-online/yjsy/errno"
)

func TestGetLoginData(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockID         string
		mockCookies    string
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/user/login?id=user123&password=pass123",
			mockID:         "202400001",
			mockCookies:    "session_cookie_value",
			expectContains: `{"code":"10000","message":"Success","data":`,
		},
		{
			name:           "bind error - missing params",
			url:            "/api/v1/user/login",
			expectContains: `{"code":"20001","message":"参数错误,`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/user/login?id=user123&password=wrongpass",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"}`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/user/login", userapi.GetLoginData)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetLoginDataRPC).To(func(ctx context.Context, req *user.GetLoginDataRequest) (string, string, error) {
				return tc.mockID, tc.mockCookies, tc.mockRPCError
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestRefreshToken(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		authHeader     string
		mockTokenType  int64
		mockStudentID  string
		mockCheckErr   error
		mockCreateErr  error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/login/refreshToken",
			authHeader:     "valid_refresh_token",
			mockTokenType:  1, // TypeRefreshToken = 1
			mockStudentID:  "102300217",
			expectContains: `"code":"10000","message":"ok"`,
		},
		{
			name:           "auth missing - no token",
			url:            "/api/v1/login/refreshToken",
			expectContains: `{"code":"30002","message":"缺失合法鉴权数据"`,
		},
		{
			name:           "check token failed",
			url:            "/api/v1/login/refreshToken",
			authHeader:     "invalid_token",
			mockCheckErr:   errno.AuthError,
			expectContains: `"code":"30001","message":"鉴权失败"`,
		},
		{
			name:           "token type is access token, not refresh token",
			url:            "/api/v1/login/refreshToken",
			authHeader:     "valid_access_token",
			mockTokenType:  0, // TypeAccessToken = 0
			expectContains: `"code":"30002","message":"token type is access token, need refresh token"`,
		},
		{
			name:           "anonymous legacy refresh token",
			url:            "/api/v1/login/refreshToken",
			authHeader:     "legacy_refresh_token",
			mockTokenType:  1, // TypeRefreshToken = 1
			expectContains: `"code":"30002","message":"鉴权无效"`,
		},
		{
			name:           "create token failed",
			url:            "/api/v1/login/refreshToken",
			authHeader:     "valid_refresh_token",
			mockTokenType:  1, // TypeRefreshToken = 1
			mockStudentID:  "102300217",
			mockCreateErr:  errno.InternalServiceError,
			expectContains: `"code":"50001","message":"内部服务错误"`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.POST("/api/v1/login/refreshToken", userapi.RefreshToken)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(mw.CheckToken).To(func(token string) (int64, string, error) {
				return tc.mockTokenType, tc.mockStudentID, tc.mockCheckErr
			}).Build()

			mockey.Mock(mw.CreateAllToken).To(func(stuID string) (string, string, error) {
				assert.Equal(t, tc.mockStudentID, stuID)
				return "", "", tc.mockCreateErr
			}).Build()

			res := ut.PerformRequest(router, consts.MethodPost, tc.url, nil,
				ut.Header{Key: "Authorization", Value: tc.authHeader})
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestGetToken(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		isGraduate     bool
		profileID      string
		mockCheckError error
		mockTokenError error
		cancelError    error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success - undergraduate (jwch)",
			url:            "/api/v1/login/access-token",
			expectContains: `"code":"10000","message":"ok"`,
		},
		{
			name:           "success - graduate (yjsy)",
			profileID:      "052106112",
			url:            "/api/v1/login/access-token",
			isGraduate:     true,
			expectContains: `"code":"10000","message":"ok"`,
		},
		{
			name:           "graduate session belongs to another student",
			url:            "/api/v1/login/access-token",
			isGraduate:     true,
			profileID:      "different",
			expectContains: `"code":"30002"`,
		},
		{
			name:           "jwch check session failed",
			url:            "/api/v1/login/access-token",
			mockCheckError: errno.AuthError,
			expectContains: `"code":"30001","message":"(jwch) check id and session failed`,
		},
		{
			name:           "yjsy check session failed",
			url:            "/api/v1/login/access-token",
			isGraduate:     true,
			mockCheckError: errno.AuthError,
			expectContains: `"code":"30001","message":"(yjsy) check id and session failed`,
		},
		{
			name:           "jwch session timeout",
			url:            "/api/v1/login/access-token",
			mockCheckError: jwchErrno.JwchTimeoutError.WithErr(context.DeadlineExceeded),
			expectContains: `"code":"30001","message":"(jwch) check id and session failed`,
		},
		{
			name:           "yjsy session timeout",
			url:            "/api/v1/login/access-token",
			isGraduate:     true,
			mockCheckError: yjsyErrno.YjsyTimeoutError.WithErr(context.DeadlineExceeded),
			expectContains: `"code":"30001","message":"(yjsy) check id and session failed`,
		},
		{
			name:           "create token failed",
			url:            "/api/v1/login/access-token",
			mockTokenError: errno.InternalServiceError,
			expectContains: `"code":"50001","message":"内部服务错误"`,
		},
		{
			name:           "cancellation unavailable",
			url:            "/api/v1/login/access-token",
			cancelError:    errno.InternalServiceError,
			expectContains: `"code":"50001","message":"登录暂未完成，请重试"`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/login/access-token", userapi.GetToken)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			cancelCalls := 0
			mockey.Mock(rpc.CancelAccountDeletionOnLoginRPC).To(func(ctx context.Context, req *user.CancelAccountDeletionOnLoginRequest) error {
				loginData, err := metainfocontext.GetLoginData(ctx)
				require.NoError(t, err)
				assert.Equal(t, "202412615623052106112", loginData.Id)
				assert.Equal(t, "test_cookies", loginData.Cookies)
				cancelCalls++
				return tc.cancelError
			}).Build()
			mockey.Mock(utils.IsGraduate).To(func(identifier string) bool {
				return tc.isGraduate
			}).Build()

			mockey.Mock((*jwch.Student).CheckSession).To(func(s *jwch.Student) error {
				return tc.mockCheckError
			}).Build()

			mockey.Mock((*yjsy.Student).GetStudentInfo).To(func(s *yjsy.Student) (*yjsy.StudentDetail, error) {
				return &yjsy.StudentDetail{StuID: tc.profileID}, tc.mockCheckError
			}).Build()

			mockey.Mock(mw.CreateAllToken).To(func(stuID string) (string, string, error) {
				assert.Equal(t, "052106112", stuID)
				return "test-access", "test-refresh", tc.mockTokenError
			}).Build()

			mockey.Mock(utils.ParseCookies).To(func(cookiesStr string) []*http.Cookie {
				return []*http.Cookie{
					{Name: "ASP.NET_SessionId", Value: "test_session"},
				}
			}).Build()

			mockey.Mock(metainfocontext.ExtractIDFromIdentifier).To(func(identifier string) string {
				return "052106112"
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil,
				ut.Header{Key: "id", Value: "202412615623052106112"},
				ut.Header{Key: "cookies", Value: "test_cookies"})
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
			assert.Equal(t, tc.mockCheckError == nil && tc.mockTokenError == nil && (!tc.isGraduate || tc.profileID == "052106112"), cancelCalls == 1)
			success := cancelCalls == 1 && tc.cancelError == nil
			assert.Equal(t, success, len(res.Result().Header.Peek("Access-Token")) > 0)
			assert.Equal(t, success, len(res.Result().Header.Peek("Refresh-Token")) > 0)
		})
	}
}

func TestTestAuth(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/login/ping",
			expectContains: `"code":"10000","message":"ok"`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/login/ping", userapi.TestAuth)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestGetUserInfo(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockInfo       *model.UserInfo
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/jwch/user/info",
			mockInfo:       &model.UserInfo{Name: "Test User"},
			expectContains: `{"code":"10000","message":"Success","data":`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/jwch/user/info",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"}`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/jwch/user/info", userapi.GetUserInfo)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetUserInfoRPC).To(func(ctx context.Context, req *user.GetUserInfoRequest) (*model.UserInfo, error) {
				return tc.mockInfo, tc.mockRPCError
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestGetGetLoginDataForYJSY(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockID         string
		mockCookies    string
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/internal/yjsy/user/login?id=user123&password=pass123",
			mockID:         "202400001",
			mockCookies:    "session_cookie_value",
			expectContains: `{"code":"10000","message":"Success","data":`,
		},
		{
			name:           "bind error - missing params",
			url:            "/api/v1/internal/yjsy/user/login",
			expectContains: `{"code":"50001","message":`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/internal/yjsy/user/login?id=user123&password=wrongpass",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"}`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/internal/yjsy/user/login", userapi.GetGetLoginDataForYJSY)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetLoginDataForYJSYRPC).To(func(ctx context.Context, req *user.GetLoginDataForYJSYRequest) (string, string, error) {
				return tc.mockID, tc.mockCookies, tc.mockRPCError
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestGetInvitationCode(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockCode       string
		mockCreatedAt  int64
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/user/invite",
			mockCode:       "ABCD1234",
			mockCreatedAt:  1690000000,
			expectContains: `{"code":"10000","message":"Success","data":`,
		},
		{
			name:           "with refresh",
			url:            "/api/v1/user/invite?is_refresh=true",
			mockCode:       "EFGH5678",
			mockCreatedAt:  1690000000,
			expectContains: `{"code":"10000","message":"Success","data":`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/user/invite",
			mockCreatedAt:  -1,
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/user/invite", userapi.GetInvitationCode)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetInvitationCodeRPC).To(func(ctx context.Context, req *user.GetInvitationCodeRequest) (string, int64, error) {
				return tc.mockCode, tc.mockCreatedAt, tc.mockRPCError
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestBindInvitation(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/user/friend/bind?invitation_code=ABCD1234",
			expectContains: `{"code":"10000","message":"ok"`,
		},
		{
			name:           "bind error",
			url:            "/api/v1/user/friend/bind",
			expectContains: `{"code":"50001","message":`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/user/friend/bind?invitation_code=ABCD1234",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"}`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/user/friend/bind", userapi.BindInvitation)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.BindInvitationRPC).To(func(ctx context.Context, req *user.BindInvitationRequest) error {
				return tc.mockRPCError
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestGetFriendList(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockInfo       []*model.UserFriendInfo
		mockRPCError   error
		expectContains string
	}

	okInfo := []*model.UserFriendInfo{
		{
			StuId: "102300217",
		},
		{
			StuId: "102300218",
		},
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/user/friend/info",
			mockInfo:       okInfo,
			expectContains: `{"code":"10000","message":"Success","data":`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/user/friend/info",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"}`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/user/friend/info", userapi.GetFriendList)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetFriendListRPC).To(func(ctx context.Context, req *user.GetFriendListRequest) ([]*model.UserFriendInfo, error) {
				return tc.mockInfo, tc.mockRPCError
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestDeleteFriend(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/user/friend/delete?student_id=1",
			expectContains: `{"code":"10000","message":"ok"`,
		},
		{
			name:           "bind error",
			url:            "/api/v1/user/friend/delete",
			expectContains: `{"code":"50001","message":`,
		},
		{
			name:           "DELETE",
			url:            "/api/v1/user/friend/delete?student_id=1",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"}`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.POST("/api/v1/user/friend/delete", userapi.DeleteFriend)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.DeleteFriendRPC).To(func(ctx context.Context, req *user.DeleteFriendRequest) error {
				return tc.mockRPCError
			}).Build()

			res := ut.PerformRequest(router, consts.MethodPost, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestCancelInvite(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/user/friend/invite/cancel",
			expectContains: `{"code":"10000","message":"ok"`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/user/friend/invite/cancel",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"}`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.POST("/api/v1/user/friend/invite/cancel", userapi.CancelInvite)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.CancelInviteRPC).To(func(ctx context.Context, req *user.CancelInviteRequest) error {
				return tc.mockRPCError
			}).Build()

			res := ut.PerformRequest(router, consts.MethodPost, tc.url, nil)
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestGetFriendMaxNum(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockData       *model.FriendMaxNumInfo
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/user/friend/max-num",
			mockData:       &model.FriendMaxNumInfo{MaxNum: 3},
			mockRPCError:   nil,
			expectContains: `{"code":"10000","message":`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/user/friend/max-num",
			mockData:       nil,
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/user/friend/max-num", userapi.GetFriendMaxNum)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetFriendMaxNumRPC).To(func(ctx context.Context, req *user.GetFriendMaxNumRequest) (*model.FriendMaxNumInfo, error) {
				if tc.mockRPCError != nil {
					return nil, tc.mockRPCError
				}
				return tc.mockData, nil
			}).Build()

			res := ut.PerformRequest(router, "GET", tc.url, nil)
			if tc.expectContains != "" {
				assert.Contains(t, string(res.Result().Body()), tc.expectContains)
			}
		})
	}
}

func TestReorderFriendList(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		body           string
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/user/friend/reorder",
			body:           `{"friend_ids":["102301002","102301003"]}`,
			expectContains: `{"code":"10000","message":"ok"`,
		},
		{
			name:           "bind error - missing body",
			url:            "/api/v1/user/friend/reorder",
			body:           "",
			expectContains: `{"code":"20001","message":"参数错误,`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/user/friend/reorder",
			body:           `{"friend_ids":["102301002"]}`,
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"}`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.POST("/api/v1/user/friend/reorder", userapi.ReorderFriendList)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.ReorderFriendListRPC).To(func(ctx context.Context, req *user.ReorderFriendListRequest) error {
				return tc.mockRPCError
			}).Build()

			var body *ut.Body
			if tc.body != "" {
				body = &ut.Body{
					Body: strings.NewReader(tc.body),
					Len:  len(tc.body),
				}
			}

			header := http.Header{}
			header.Set("Content-Type", "application/json")

			res := ut.PerformRequest(router, consts.MethodPost, tc.url, body, ut.Header{
				Key:   "Content-Type",
				Value: "application/json",
			})
			assert.Equal(t, consts.StatusOK, res.Result().StatusCode())
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestAccountDeletionRoutes(t *testing.T) {
	gateway := server.New()
	apirouter.Register(gateway)
	const submit = "/api/v1/user/account-deletion-requests"
	const admin = "/api/v1/admin/account-deletion-requests"

	type testCase struct {
		name           string
		method         string
		url            string
		headers        []ut.Header
		expectExact    string
		expectContains string
		expectRPCCalls int
	}

	submitCases := []testCase{
		{
			name:           "missing auth token",
			method:         consts.MethodPost,
			url:            submit,
			expectContains: `"code":"30002"`,
		},
		{
			name:   "mismatched id header rejected by GetHeaderParams",
			method: consts.MethodPost,
			url:    submit,
			headers: []ut.Header{
				{Key: "Authorization", Value: "access"},
				{Key: "Id", Value: "202412615623052106112"},
				{Key: "Cookies", Value: "test_cookies"},
			},
			expectContains: `"code":"30002"`,
		},
		{
			name:   "valid auth and login headers succeed",
			method: consts.MethodPost,
			url:    submit,
			headers: []ut.Header{
				{Key: "Authorization", Value: "access"},
				{Key: "Id", Value: "202412615623102300217"},
				{Key: "Cookies", Value: "test_cookies"},
			},
			expectExact:    `{"code":"10000","message":"Success","data":{"id":7,"status":"pending","cooldown_ends_at":12345}}`,
			expectRPCCalls: 1,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range submitCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(mw.CheckToken).To(func(token string) (int64, string, error) {
				if token == "access" {
					return constants.TypeAccessToken, "102300217", nil
				}
				return constants.TypeRefreshToken, "102300217", nil
			}).Build()
			mockey.Mock(mw.CreateAllToken).Return("access", "refresh", nil).Build()
			call := mockey.Mock(rpc.SubmitAccountDeletionRPC).To(func(
				ctx context.Context, req *user.SubmitAccountDeletionRequest,
			) (*model.AccountDeletionRecord, error) {
				loginData, err := metainfocontext.GetLoginData(ctx)
				require.NoError(t, err)
				require.Equal(t, "102300217", metainfocontext.ExtractIDFromLoginData(loginData))
				return &model.AccountDeletionRecord{Id: 7, Status: "pending", CooldownEndsAt: 12345}, nil
			}).Build()

			res := ut.PerformRequest(gateway.Engine, tc.method, tc.url, nil, tc.headers...)
			if tc.expectExact != "" {
				require.JSONEq(t, tc.expectExact, res.Body.String())
			}
			if tc.expectContains != "" {
				require.Contains(t, res.Body.String(), tc.expectContains)
			}
			require.Equal(t, tc.expectRPCCalls, call.Times())
		})
	}

	adminCases := []testCase{
		{
			name:           "list missing secret",
			method:         consts.MethodGet,
			url:            admin,
			expectContains: `"code":"20001"`,
		},
		{
			name:           "list invalid admin secret",
			method:         consts.MethodGet,
			url:            admin + "?secret=wrong",
			expectContains: `"code":"30002"`,
		},
		{
			name:        "list success",
			method:      consts.MethodGet,
			url:         admin + "?secret=admin&status=completed&page_num=2&page_size=10",
			expectExact: `{"code":"10000","message":"ok","data":{"items":[],"total":0}}`,
		},
		{
			name:           "complete missing secret",
			method:         consts.MethodPost,
			url:            admin + "/7/complete",
			expectContains: `"code":"20001"`,
		},
		{
			name:           "complete invalid admin secret",
			method:         consts.MethodPost,
			url:            admin + "/7/complete?secret=wrong",
			expectContains: `"code":"30002"`,
		},
		{
			name:           "complete uses path id over query id",
			method:         consts.MethodPost,
			url:            admin + "/7/complete?secret=admin&id=42",
			expectContains: `"code":"10000"`,
		},
	}

	for _, tc := range adminCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.ListAccountDeletionRequestsRPC).To(func(
				_ context.Context, r *user.ListAccountDeletionRequestsRequest,
			) (*user.ListAccountDeletionRequestsResponse, error) {
				if r.Secret != "admin" {
					return nil, errno.AuthInvalid
				}
				require.Equal(t, "completed", r.GetStatus())
				require.EqualValues(t, 2, r.GetPageNum())
				require.EqualValues(t, 10, r.GetPageSize())
				return &user.ListAccountDeletionRequestsResponse{}, nil
			}).Build()
			mockey.Mock(rpc.CompleteAccountDeletionRPC).To(func(_ context.Context, r *user.CompleteAccountDeletionRequest) error {
				require.EqualValues(t, 7, r.Id)
				if r.Secret != "admin" {
					return errno.AuthInvalid
				}
				return nil
			}).Build()

			res := ut.PerformRequest(gateway.Engine, tc.method, tc.url, nil, tc.headers...)
			if tc.expectExact != "" {
				require.JSONEq(t, tc.expectExact, res.Body.String())
			}
			if tc.expectContains != "" {
				require.Contains(t, res.Body.String(), tc.expectContains)
			}
		})
	}
}
