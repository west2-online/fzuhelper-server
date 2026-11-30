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
	stdctx "context"
	"math"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	kitexmodel "github.com/west2-online/fzuhelper-server/kitex_gen/model"
	metainfoContext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/db"
	dbmodel "github.com/west2-online/fzuhelper-server/pkg/db/model"
	userDB "github.com/west2-online/fzuhelper-server/pkg/db/user"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
)

func TestSubmitAndCancelAccountDeletion(t *testing.T) {
	type testCase struct {
		name            string
		loginData       *kitexmodel.LoginData
		expectStuID     string
		expectErrorCode int64
	}

	testCases := []testCase{
		{
			name:            "missing loginData in context",
			loginData:       nil,
			expectErrorCode: errno.ParamMissingHeader.ErrorCode,
		},
		{
			name:            "empty extracted stuID",
			loginData:       &kitexmodel.LoginData{Id: "bad", Cookies: "c"},
			expectErrorCode: errno.AuthMissing.ErrorCode,
		},
		{
			name:        "success",
			loginData:   &kitexmodel.LoginData{Id: "202412615623102300217", Cookies: "c"},
			expectStuID: "102300217",
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			ctx := stdctx.Background()
			if tc.loginData != nil {
				ctx = metainfoContext.WithLoginData(ctx, tc.loginData)
			}
			svc := &UserService{ctx: ctx, db: &db.Database{User: new(userDB.DBUser)}}

			mockey.Mock((*userDB.DBUser).SubmitAccountDeletion).To(func(_ *userDB.DBUser, _ stdctx.Context, stuID string) (*dbmodel.AccountDeletionRequest, error) {
				require.Equal(t, tc.expectStuID, stuID)
				return &dbmodel.AccountDeletionRequest{ID: 7, StuID: stuID, Status: dbmodel.DeletionPending}, nil
			}).Build()
			mockey.Mock((*userDB.DBUser).CancelAccountDeletionOnLogin).To(func(_ *userDB.DBUser, _ stdctx.Context, stuID string) error {
				require.Equal(t, tc.expectStuID, stuID)
				return nil
			}).Build()

			rec, err := svc.SubmitAccountDeletion()
			cancelErr := svc.CancelAccountDeletionOnLogin()
			if tc.expectErrorCode != 0 {
				require.Error(t, err)
				assert.Equal(t, tc.expectErrorCode, errno.ConvertErr(err).ErrorCode)
				require.Error(t, cancelErr)
				assert.Equal(t, tc.expectErrorCode, errno.ConvertErr(cancelErr).ErrorCode)
			} else {
				require.NoError(t, err)
				assert.Equal(t, int64(7), rec.ID)
				require.NoError(t, cancelErr)
			}
		})
	}
}

func TestCompleteAccountDeletion(t *testing.T) {
	type testCase struct {
		name            string
		pwdValid        bool
		id              int64
		mockCompleted   bool
		mockExist       bool
		mockStatus      string
		expectErrorCode int64
	}

	testCases := []testCase{
		{
			name:            "invalid admin secret",
			pwdValid:        false,
			id:              1,
			expectErrorCode: errno.AuthInvalid.ErrorCode,
		},
		{
			name:            "non-positive id",
			pwdValid:        true,
			id:              0,
			expectErrorCode: errno.ParamErrorCode,
		},
		{
			name:          "completes directly when db updates row",
			pwdValid:      true,
			id:            7,
			mockCompleted: true,
		},
		{
			name:            "record not found",
			pwdValid:        true,
			id:              7,
			mockCompleted:   false,
			mockExist:       false,
			expectErrorCode: errno.BizNotExist,
		},
		{
			name:          "already completed is idempotent",
			pwdValid:      true,
			id:            7,
			mockCompleted: false,
			mockExist:     true,
			mockStatus:    dbmodel.DeletionCompleted,
		},
		{
			name:            "already canceled returns BizLogicCode",
			pwdValid:        true,
			id:              7,
			mockCompleted:   false,
			mockExist:       true,
			mockStatus:      dbmodel.DeletionCancelled,
			expectErrorCode: errno.BizLogicCode,
		},
		{
			name:            "still in cooldown returns BizLimitCode",
			pwdValid:        true,
			id:              7,
			mockCompleted:   false,
			mockExist:       true,
			mockStatus:      dbmodel.DeletionPending,
			expectErrorCode: errno.BizLimitCode,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			svc := &UserService{ctx: stdctx.Background(), db: &db.Database{User: new(userDB.DBUser)}}
			mockey.Mock(utils.CheckPwd).Return(tc.pwdValid).Build()
			mockey.Mock((*userDB.DBUser).CompleteAccountDeletion).Return(tc.mockCompleted, nil).Build()
			mockey.Mock((*userDB.DBUser).GetAccountDeletionByID).Return(tc.mockExist, &dbmodel.AccountDeletionRequest{Status: tc.mockStatus}, nil).Build()

			err := svc.CompleteAccountDeletion("admin", tc.id)
			if tc.expectErrorCode != 0 {
				require.Error(t, err)
				assert.Equal(t, tc.expectErrorCode, errno.ConvertErr(err).ErrorCode)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestListAccountDeletionRequests(t *testing.T) {
	type testCase struct {
		name            string
		pwdValid        bool
		status          string
		page            int64
		size            int64
		expectOffset    int
		expectLimit     int
		expectErrorCode int64
	}

	testCases := []testCase{
		{
			name:            "invalid admin secret",
			pwdValid:        false,
			page:            1,
			size:            20,
			expectErrorCode: errno.AuthInvalid.ErrorCode,
		},
		{
			name:         "defaults for non-positive page and size",
			pwdValid:     true,
			status:       dbmodel.DeletionPending,
			page:         0,
			size:         0,
			expectOffset: 0,
			expectLimit:  20,
		},
		{
			name:         "clamps size to maxSize",
			pwdValid:     true,
			status:       dbmodel.DeletionPending,
			page:         3,
			size:         150,
			expectOffset: 200,
			expectLimit:  100,
		},
		{
			name:            "invalid status",
			pwdValid:        true,
			status:          "invalid",
			page:            1,
			size:            20,
			expectErrorCode: errno.ParamErrorCode,
		},
		{
			name:            "page overflow",
			pwdValid:        true,
			page:            math.MaxInt64,
			size:            100,
			expectErrorCode: errno.ParamErrorCode,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			svc := &UserService{ctx: stdctx.Background(), db: &db.Database{User: new(userDB.DBUser)}}
			mockey.Mock(utils.CheckPwd).Return(tc.pwdValid).Build()
			mockey.Mock((*userDB.DBUser).ListAccountDeletionRequests).To(func(
				_ *userDB.DBUser, _ stdctx.Context, status string, offset, limit int,
			) ([]dbmodel.AccountDeletionRequest, int64, error) {
				require.Equal(t, tc.status, status)
				require.Equal(t, tc.expectOffset, offset)
				require.Equal(t, tc.expectLimit, limit)
				return nil, 0, nil
			}).Build()

			_, _, err := svc.ListAccountDeletionRequests("admin", tc.status, tc.page, tc.size)
			if tc.expectErrorCode != 0 {
				require.Error(t, err)
				assert.Equal(t, tc.expectErrorCode, errno.ConvertErr(err).ErrorCode)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
